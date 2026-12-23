package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type MOSObject struct{ SHA256, ETag string }

func mosBytes(r io.Reader) ([]byte, string, error) {
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, "", errors.New("failed to read MOS object contents")
	}
	if len(b) > limit {
		return nil, "", errors.New("MOS object exceeds 16 MiB")
	}
	return b, fmt.Sprintf("%x", sha256.Sum256(b)), nil
}

func (m *MOS) Object(ctx context.Context, bucket, key string) (*MOSObject, error) {
	if !m.owned[bucket] {
		_, err := m.Bucket(ctx, bucket)
		return nil, err
	}
	o, err := m.s.GetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: &key})
	// A gateway can also return 404. Only the S3 missing-key response
	// confirms absence in a bucket listed in the owner inventory.
	var missing *types.NoSuchKey
	if mosAbsent(err) && errors.As(err, &missing) {
		return nil, nil
	}
	if err != nil {
		return nil, mosError(err)
	}
	defer o.Body.Close()
	if aws.ToString(o.ETag) == "" {
		return nil, errors.New("MOS object has no ETag for conditional updates")
	}
	_, digest, err := mosBytes(o.Body)
	if err != nil {
		return nil, err
	}
	return &MOSObject{SHA256: digest, ETag: *o.ETag}, nil
}

func (m *MOS) PutObject(ctx context.Context, bucket, key, source, digest, etag, previous string) (string, error) {
	if !m.owned[bucket] {
		return "", errors.New("MOS bucket absent from owner inventory")
	}
	f, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("source must be a regular file")
	}
	b, actual, err := mosBytes(f)
	if err != nil {
		return "", err
	}
	if actual != digest {
		return "", errors.New("file does not match the planned SHA-256 digest")
	}
	current, err := m.Object(ctx, bucket, key)
	if err != nil {
		return "", err
	}
	p := &s3.PutObjectInput{Bucket: &bucket, Key: &key, Body: bytes.NewReader(b)}
	if etag == "" {
		if current != nil {
			return "", errors.New("object exists; import before managing it")
		}
		p.IfNoneMatch = aws.String("*")
	} else {
		if current == nil || current.ETag != etag || current.SHA256 != previous {
			return "", errors.New("object changed since planning; refresh first")
		}
		if current.SHA256 == actual {
			return etag, nil
		}
		p.IfMatch = &etag
	}
	out, err := m.s.PutObject(ctx, p)
	if err != nil {
		return "", mosError(err)
	}
	return aws.ToString(out.ETag), nil
}

func (m *MOS) DeleteObject(ctx context.Context, bucket, key, etag, previous string) error {
	current, err := m.Object(ctx, bucket, key)
	if err != nil || current == nil {
		return err
	}
	if current.ETag != etag || current.SHA256 != previous {
		return errors.New("object changed since planning; refresh before deleting")
	}
	_, err = m.s.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &bucket, Key: &key, IfMatch: &etag})
	if err != nil && !mosAbsent(err) {
		return mosError(err)
	}
	remaining, err := m.Object(ctx, bucket, key)
	if remaining != nil {
		return errors.New("object is still visible after deletion")
	}
	return err
}
