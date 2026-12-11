package memory

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func TestPostgresStore_Integration(t *testing.T) {
	if os.Getenv("MEMOS_INTEGRATION") == "" {
		t.Skip("set MEMOS_INTEGRATION=1 and the DB_* variables to run against PostgreSQL with pgvector")
	}
	ctx := context.Background()

	_ = godotenv.Load("../../.env")

	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")
	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	dbName := os.Getenv("DB_NAME")
	secretKey := []byte(os.Getenv("ENCRYPTION_KEY"))

	connStr := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, password, host, port, dbName)
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		t.Fatalf("Failed to open db: %v", err)
	}
	defer db.Close()

	store := &SQLStore{db: db, secretKey: secretKey}

	err = store.InitTables(ctx)
	if err != nil {
		t.Fatalf("Failed to init tables: %v", err)
	}

	// Clear tables before the test
	_, _ = db.ExecContext(ctx, "DELETE FROM memory_embeddings; DELETE FROM episodes; DELETE FROM user_profile;")

	// --- TEST 1: VECTOR SEARCH (384 dimensions) ---

	// Build test vectors of the correct dimension 384
	vecSpace := make([]float32, 384)
	vecSpace[0] = 1.0 // Signal in the first coordinate

	vecCooking := make([]float32, 384)
	vecCooking[383] = 1.0 // Signal in the last coordinate

	vecQuery := make([]float32, 384)
	vecQuery[0] = 0.9 // Query is close to vecSpace

	ep1 := Episode{
		ID:               "id-space",
		ContentEncrypted: "Spacecraft are traversing the expanses of the universe",
		Tag:              "space",
		CreatedAt:        time.Now().Unix(),
	}
	ep2 := Episode{
		ID:               "id-cooking",
		ContentEncrypted: "The recipe for the perfect Margherita pizza",
		Tag:              "cooking",
		CreatedAt:        time.Now().Unix(),
	}

	if err := store.SaveEpisode(ctx, ep1, vecSpace); err != nil {
		t.Fatalf("Failed to save ep1: %v", err)
	}
	if err := store.SaveEpisode(ctx, ep2, vecCooking); err != nil {
		t.Fatalf("Failed to save ep2: %v", err)
	}

	results, err := store.GetRelevantContext(ctx, vecQuery, 1)
	if err != nil {
		t.Fatalf("Failed to get relevant context: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(results))
	}
	if results[0].ID != "id-space" {
		t.Errorf("Wrong episode found! Expected 'id-space', got '%s'", results[0].ID)
	}

	// --- TEST 2: USER PROFILE ---

	fact := ProfileFact{
		Key:            "user_name",
		ValueEncrypted: "Alex",
		IsPinned:       true,
	}

	if err := store.SaveProfileFact(ctx, fact); err != nil {
		t.Fatalf("Failed to save profile fact: %v", err)
	}

	profile, err := store.GetUserProfile(ctx)
	if err != nil {
		t.Fatalf("Failed to get user profile: %v", err)
	}

	if len(profile) != 1 {
		t.Fatalf("Expected 1 fact in profile, got %d", len(profile))
	}

	if profile[0].Key != "user_name" || profile[0].ValueEncrypted != "Alex" || !profile[0].IsPinned {
		t.Errorf("Profile fact mismatch! Got: %+v", profile[0])
	}
}
