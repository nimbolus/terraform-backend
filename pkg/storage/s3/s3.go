package s3

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/nimbolus/terraform-backend/pkg/storage"
	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

const Name = "s3"

const objectSuffix = ".tfstate"

type S3Storage struct {
	client *minio.Client
	bucket string
}

func NewS3Storage(endpoint, bucket, accessKey, secretKey string, useSSL bool) (*S3Storage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize minio client: %w", err)
	}

	if exists, err := client.BucketExists(context.Background(), bucket); err != nil {
		return nil, fmt.Errorf("failed to check for bucket: %w", err)
	} else if !exists {
		if err = client.MakeBucket(context.Background(), bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("bucket does not exist and creation failed: %w", err)
		}
	}

	return &S3Storage{
		client: client,
		bucket: bucket,
	}, nil
}

func (s *S3Storage) GetName() string {
	return Name
}

func (s *S3Storage) SaveState(state *terraform.State) error {
	r := bytes.NewReader(state.Data)
	_, err := s.client.PutObject(context.Background(), s.bucket, getObjectName(state.ID), r, r.Size(), minio.PutObjectOptions{
		ContentType: "application/octet-stream",
	})
	return err
}

func (s *S3Storage) GetState(id string) (*terraform.State, error) {
	state := &terraform.State{
		ID: id,
	}

	obj, err := s.client.GetObject(context.Background(), s.bucket, getObjectName(id), minio.GetObjectOptions{})
	if err != nil {
		return state, err
	}
	defer func() { _ = obj.Close() }()

	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(obj); err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, storage.ErrStateNotFound
		}
		return state, err
	}

	state.Data = buf.Bytes()
	return state, nil
}

func (s *S3Storage) DeleteState(id string) error {
	return s.client.RemoveObject(context.Background(), s.bucket, getObjectName(id), minio.RemoveObjectOptions{})
}

func (s *S3Storage) ListStateIDs() ([]string, error) {
	var ids []string

	for obj := range s.client.ListObjects(context.Background(), s.bucket, minio.ListObjectsOptions{}) {
		if obj.Err != nil {
			return nil, obj.Err
		}

		if id, ok := strings.CutSuffix(obj.Key, objectSuffix); ok {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

func getObjectName(id string) string {
	return id + objectSuffix
}
