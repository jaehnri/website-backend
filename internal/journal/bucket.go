package journal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"

	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"
)

const (
	BucketEnv = "GCS_BUCKET_ENV"

	// MaxAttempts is how many times changeList tries before giving up.
	MaxAttempts = 5
)

// bucket keeps files. It's Google Cloud Storage, except in tests.
type bucket interface {
	// read returns a file and its generation, which changes every time the file is
	// written. It returns storage.ErrObjectNotExist if there's no such file.
	read(ctx context.Context, name string) ([]byte, int64, error)

	// write replaces a file, but only if its generation is still the given one, which
	// is 0 for new files. Otherwise, it returns an error that isConflict recognizes.
	write(ctx context.Context, name string, content []byte, generation int64) error

	// delete removes a file. It's fine if there's no such file.
	delete(ctx context.Context, name string) error
}

type gcsBucket struct {
	handle *storage.BucketHandle
}

func newGCSBucket() *gcsBucket {
	name, exists := os.LookupEnv(BucketEnv)
	if !exists {
		log.Panic("couldn't retrieve GCS bucket")
	}

	client, err := storage.NewClient(context.Background())
	if err != nil {
		log.Fatalf("failed to create GCS client: %v", err)
	}

	return &gcsBucket{handle: client.Bucket(name)}
}

func (b *gcsBucket) read(ctx context.Context, name string) ([]byte, int64, error) {
	reader, err := b.handle.Object(name).NewReader(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer reader.Close()

	content, err := io.ReadAll(reader)
	return content, reader.Attrs.Generation, err
}

func (b *gcsBucket) write(ctx context.Context, name string, content []byte, generation int64) error {
	// See https://cloud.google.com/storage/docs/request-preconditions.
	conditions := storage.Conditions{GenerationMatch: generation}
	if generation == 0 {
		conditions = storage.Conditions{DoesNotExist: true}
	}

	writer := b.handle.Object(name).If(conditions).NewWriter(ctx)
	_, err := writer.Write(content)
	return errors.Join(err, writer.Close())
}

func (b *gcsBucket) delete(ctx context.Context, name string) error {
	err := b.handle.Object(name).Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}

func isConflict(err error) bool {
	var apiError *googleapi.Error
	return errors.As(err, &apiError) && apiError.Code == http.StatusPreconditionFailed
}

// readList reads a JSON file that has a list. The list is empty if there's no file yet.
func readList[T any](ctx context.Context, b bucket, name string) ([]T, int64, error) {
	list := []T{} // Not nil, so that it becomes [] instead of null.

	content, generation, err := b.read(ctx, name)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return list, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}

	err = json.Unmarshal(content, &list)
	return list, generation, err
}

// changeList reads a list, changes it and writes it back. If someone else changed it in
// the meantime, it starts again from the new list, so that no change gets lost.
func changeList[T any](ctx context.Context, b bucket, name string, change func([]T) []T) error {
	for attempt := 1; ; attempt++ {
		list, generation, err := readList[T](ctx, b, name)
		if err != nil {
			return err
		}

		content, err := json.Marshal(change(list))
		if err != nil {
			return err
		}

		err = b.write(ctx, name, content, generation)
		if !isConflict(err) || attempt == MaxAttempts {
			return err
		}
	}
}
