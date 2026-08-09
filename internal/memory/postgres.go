// Package memory persists episodes and profile facts in PostgreSQL with encryption.
package memory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mipecx/memos/internal/crypto"
)

// SQLStore manages long-term memory persistence in PostgreSQL.
type SQLStore struct {
	db        *sql.DB
	secretKey []byte
}

// NewSQLStore creates and returns a new instance of SQLStore.
func NewSQLStore(db *sql.DB, secretKey []byte) *SQLStore {
	return &SQLStore{
		db:        db,
		secretKey: secretKey,
	}
}

// ProfileFact represents a specific recorded fact about the user.
type ProfileFact struct {
	Key            string
	ValueEncrypted string // Decrypted content is stored here after retrieval
	IsPinned       bool
}

// SaveEpisode persists an episode with its embedding in a single transaction.
func (s *SQLStore) SaveEpisode(ctx context.Context, e Episode, embedding []float32) error {
	encrypted, err := crypto.Encrypt(s.secretKey, []byte(e.ContentEncrypted))
	if err != nil {
		return fmt.Errorf("crypto error: %w", err)
	}

	var strValues []string
	for _, v := range embedding {
		strValues = append(strValues, fmt.Sprintf("%g", v))
	}
	vectorStr := "[" + strings.Join(strValues, ",") + "]"

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO episodes (id, content_encrypted, tag, created_at) 
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE 
		SET content_encrypted = EXCLUDED.content_encrypted, 
		    tag = EXCLUDED.tag;
	`, e.ID, encrypted, e.Tag, e.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to insert episode: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO memory_embeddings (episode_id, embedding) 
		VALUES ($1, $2)
		ON CONFLICT (episode_id) DO UPDATE 
		SET embedding = EXCLUDED.embedding;
	`, e.ID, vectorStr)
	if err != nil {
		return fmt.Errorf("failed to insert embedding: %w", err)
	}

	return tx.Commit()
}

// GetRelevantContext returns the top-N most similar episodes for the query embedding, decrypted.
func (s *SQLStore) GetRelevantContext(ctx context.Context, queryEmbedding []float32, limit int) ([]Episode, error) {
	var strValues []string
	for _, v := range queryEmbedding {
		strValues = append(strValues, fmt.Sprintf("%g", v))
	}
	vectorStr := "[" + strings.Join(strValues, ",") + "]"

	rows, err := s.db.QueryContext(ctx, `
		SELECT e.id, e.content_encrypted, e.tag, e.created_at 
		FROM episodes e
		JOIN memory_embeddings m ON e.id = m.episode_id
		ORDER BY m.embedding <=> $1
		LIMIT $2;
	`, vectorStr, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query relevant context: %w", err)
	}
	defer rows.Close()

	var episodes []Episode
	for rows.Next() {
		var ep Episode
		var encryptedBytes []byte

		if err := rows.Scan(&ep.ID, &encryptedBytes, &ep.Tag, &ep.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan episode: %w", err)
		}

		decrypted, decryptErr := crypto.Decrypt(s.secretKey, encryptedBytes)
		if decryptErr != nil {
			return nil, fmt.Errorf("failed to decrypt episode content: %w", decryptErr)
		}
		ep.ContentEncrypted = string(decrypted)

		episodes = append(episodes, ep)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error in get relevant context: %w", err)
	}

	return episodes, nil
}

// InitTables creates the required tables and enables the pgvector extension.
func (s *SQLStore) InitTables(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS vector;")
	if err != nil {
		return fmt.Errorf("failed to enable pgvector: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS episodes (
			id TEXT PRIMARY KEY,
			content_encrypted BYTEA NOT NULL,
			tag TEXT NOT NULL,
			created_at BIGINT NOT NULL
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create episodes table: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS memory_embeddings (
			episode_id TEXT REFERENCES episodes(id) ON DELETE CASCADE,
			embedding VECTOR(384) NOT NULL,
			PRIMARY KEY (episode_id)
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create embeddings table: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS user_profile (
			key TEXT PRIMARY KEY,
			value_encrypted BYTEA NOT NULL,
			is_pinned BOOLEAN NOT NULL DEFAULT FALSE
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create user_profile table: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS chat_logs (
			id SERIAL PRIMARY KEY,
			role VARCHAR(10) NOT NULL,
			content_encrypted BYTEA NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create chat_logs table: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_chat_logs_created_at ON chat_logs (created_at);
	`)
	if err != nil {
		return fmt.Errorf("failed to create chat_logs index: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS daily_summaries (
			id SERIAL PRIMARY KEY,
			summary TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create daily_summaries table: %w", err)
	}

	// created_at used to be DATE, which broke maintenance matching; migrate in place.
	_, err = s.db.ExecContext(ctx, `
		DO $$ BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'daily_summaries'
				  AND column_name = 'created_at'
				  AND data_type = 'date'
			) THEN
				ALTER TABLE daily_summaries
					ALTER COLUMN created_at TYPE TIMESTAMP
					USING created_at::timestamp;
			END IF;
		END $$;
	`)
	if err != nil {
		return fmt.Errorf("failed to migrate daily_summaries.created_at: %w", err)
	}

	return nil
}

// SaveProfileFact saves or updates a profile fact, ensuring the value is encrypted.
func (s *SQLStore) SaveProfileFact(ctx context.Context, fact ProfileFact) error {
	encryptedValue, err := crypto.Encrypt(s.secretKey, []byte(fact.ValueEncrypted))
	if err != nil {
		return fmt.Errorf("crypto error while encrypting profile fact: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO user_profile (key, value_encrypted, is_pinned)
		VALUES ($1, $2, $3)
		ON CONFLICT (key) DO UPDATE
		SET value_encrypted = EXCLUDED.value_encrypted,
		    is_pinned = EXCLUDED.is_pinned;
	`, fact.Key, encryptedValue, fact.IsPinned)
	if err != nil {
		return fmt.Errorf("failed to save profile fact: %w", err)
	}

	return nil
}

// GetUserProfile returns all stored profile facts, decrypted.
func (s *SQLStore) GetUserProfile(ctx context.Context) ([]ProfileFact, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT key, value_encrypted, is_pinned FROM user_profile")
	if err != nil {
		return nil, fmt.Errorf("failed to query user profile: %w", err)
	}
	defer rows.Close()

	var profile []ProfileFact
	for rows.Next() {
		var fact ProfileFact
		var encryptedValue []byte

		if err := rows.Scan(&fact.Key, &encryptedValue, &fact.IsPinned); err != nil {
			return nil, fmt.Errorf("failed to scan profile fact: %w", err)
		}

		decrypted, err := crypto.Decrypt(s.secretKey, encryptedValue)
		if err != nil {
			return nil, fmt.Errorf("crypto error while decrypting profile fact: %w", err)
		}
		fact.ValueEncrypted = string(decrypted)

		profile = append(profile, fact)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows error in get user profile: %w", err)
	}

	return profile, nil
}

// Encrypt encrypts a string into bytes using the store's secret key.
func (s *SQLStore) Encrypt(plainText string) ([]byte, error) {
	return crypto.Encrypt(s.secretKey, []byte(plainText))
}

// Decrypt decrypts bytes back into a plain text string using the store's secret key.
func (s *SQLStore) Decrypt(cipherText []byte) (string, error) {
	decryptedBytes, err := crypto.Decrypt(s.secretKey, cipherText)
	if err != nil {
		return "", err
	}
	return string(decryptedBytes), nil
}

// GetFullProfile loads all facts and formats them into a single string for system context injection.
func (s *SQLStore) GetFullProfile(ctx context.Context) (string, error) {
	facts, err := s.GetUserProfile(ctx)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	sb.WriteString("User Profile Data:\n")
	for _, f := range facts {
		fmt.Fprintf(&sb, "- %s: %s\n", f.Key, f.ValueEncrypted)
	}
	return sb.String(), nil
}

// SaveDailySummary records the daily log summary into the database.
func (s *SQLStore) SaveDailySummary(ctx context.Context, summary string) error {
	query := `INSERT INTO daily_summaries (summary, created_at) VALUES ($1, $2)`
	_, err := s.db.ExecContext(ctx, query, summary, time.Now())
	if err != nil {
		return fmt.Errorf("failed to insert daily summary: %w", err)
	}
	return nil
}

func (s *SQLStore) UpdateDailySummary(ctx context.Context, summary string) error {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	query := `UPDATE daily_summaries SET summary = $1 WHERE created_at >= $2`
	_, err := s.db.ExecContext(ctx, query, summary, startOfDay)
	if err != nil {
		return fmt.Errorf("failed to update daily summary: %w", err)
	}
	return nil
}
