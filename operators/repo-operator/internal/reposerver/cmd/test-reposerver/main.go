package main

import (
	"context"
	"fmt"
	"log"

	"github.com/sergiopr89/repo-operator/internal/reposerver"
)

func main() {
	ctx := context.Background()

	client := reposerver.NewClient("http://localhost:3000")

	repositoryName := "test-repo"
	repositoryURL := "https://example.com/test-repo.git"
	defaultBranch := "main"

	fmt.Println("=== STEP 1: Initial lookup ===")

	repo, err := client.GetByURL(ctx, repositoryURL)
	if err != nil {
		log.Fatal(err)
	}

	if repo != nil {
		fmt.Printf("Repository already exists: ID=%d\n", repo.ID)

		// Clean up previous executions so the test is repeatable.
		if err := client.Delete(ctx, repo.ID); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Println("\n=== STEP 2: First creation ===")

	repo, err = client.GetByURL(ctx, repositoryURL)
	if err != nil {
		log.Fatal(err)
	}

	if repo == nil {
		repo, err = client.Create(
			ctx,
			repositoryName,
			repositoryURL,
			defaultBranch,
		)
		if err != nil {
			log.Fatal(err)
		}
	}

	fmt.Printf("Created repository: ID=%d, URL=%s\n", repo.ID, repo.URL)

	firstID := repo.ID

	fmt.Println("\n=== STEP 3: Second creation (idempotency) ===")

	existingRepo, err := client.GetByURL(ctx, repositoryURL)
	if err != nil {
		log.Fatal(err)
	}

	if existingRepo == nil {
		repo, err = client.Create(
			ctx,
			repositoryName,
			repositoryURL,
			defaultBranch,
		)
		if err != nil {
			log.Fatal(err)
		}
	} else {
		repo = existingRepo
		fmt.Println("Repository already exists. Skipping POST.")
	}

	if repo.ID != firstID {
		log.Fatalf("Idempotency failure: expected ID %d, got %d", firstID, repo.ID)
	}

	fmt.Printf("Same repository preserved: ID=%d\n", repo.ID)

	fmt.Println("\n=== STEP 4: Delete ===")

	if err := client.Delete(ctx, repo.ID); err != nil {
		log.Fatal(err)
	}

	fmt.Println("Repository deleted successfully.")

	fmt.Println("\n=== STEP 5: Delete again (idempotency) ===")

	if err := client.Delete(ctx, repo.ID); err != nil {
		log.Fatal(err)
	}

	fmt.Println("Second delete succeeded.")

	fmt.Println("\n=== STEP 6: Final verification ===")

	repo, err = client.GetByURL(ctx, repositoryURL)
	if err != nil {
		log.Fatal(err)
	}

	if repo != nil {
		log.Fatal("Test failed: repository still exists")
	}

	fmt.Println("Repository does not exist. All tests passed!")
}
