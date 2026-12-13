package storage_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CliqRelay/cliqrelay/interfaces"
	"github.com/CliqRelay/cliqrelay/services/storage"
	"github.com/CliqRelay/cliqrelay/types"
)

const (
	testBucket = "test-bucket"
	testKey    = "guides/g/steps/s/1.webp"
)

const (
	accessDeniedErrorXML = `<?xml version="1.0" encoding="UTF-8"?><Error><Code>AccessDenied</Code><Message>Access Denied.</Message></Error>`
	noSuchKeyErrorXML    = `<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code><Message>The specified key does not exist.</Message></Error>`
	internalErrorXML     = `<?xml version="1.0" encoding="UTF-8"?><Error><Code>InternalError</Code><Message>We encountered an internal error. Please try again.</Message></Error>`
	copyObjectResultXML  = `<?xml version="1.0" encoding="UTF-8"?><CopyObjectResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><ETag>"abc123"</ETag><LastModified>2024-01-02T15:04:05.000Z</LastModified></CopyObjectResult>`
	deleteResultXML      = `<?xml version="1.0" encoding="UTF-8"?><DeleteResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></DeleteResult>`
)

type fakeS3Response struct {
	statusCode int
	body       string
}

type capturedS3Request struct {
	method string
	path   string
	query  url.Values
	header http.Header
	body   string
}

type fakeS3Transport struct {
	responses []fakeS3Response
	requests  []capturedS3Request
	readErr   error
}

func (t *fakeS3Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		read, err := io.ReadAll(req.Body)
		if err != nil {
			t.readErr = err
		}
		body = read
		_ = req.Body.Close()
	}

	t.requests = append(t.requests, capturedS3Request{
		method: req.Method,
		path:   req.URL.Path,
		query:  req.URL.Query(),
		header: req.Header.Clone(),
		body:   string(body),
	})

	if len(t.responses) == 0 {
		return nil, fmt.Errorf("unexpected S3 request: %s %s", req.Method, req.URL.Path)
	}

	response := t.responses[0]
	t.responses = t.responses[1:]

	return &http.Response{
		StatusCode:    response.statusCode,
		Header:        make(http.Header),
		Body:          io.NopCloser(strings.NewReader(response.body)),
		ContentLength: int64(len(response.body)),
		Request:       req,
	}, nil
}

type s3StorageServiceFixture struct {
	service   interfaces.StorageService
	transport *fakeS3Transport
}

func newS3StorageServiceFixture(t *testing.T) *s3StorageServiceFixture {
	t.Helper()

	transport := &fakeS3Transport{}

	awsCfg := aws.Config{
		Region:           "us-east-1",
		Credentials:      credentials.NewStaticCredentialsProvider("test-access-key", "test-secret-key", ""),
		RetryMaxAttempts: 1,
	}
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.HTTPClient = &http.Client{Transport: transport}
		o.UsePathStyle = true
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})

	fixture := &s3StorageServiceFixture{
		service:   storage.NewS3StorageService(client),
		transport: transport,
	}

	t.Cleanup(func() {
		if len(fixture.transport.responses) > 0 {
			t.Errorf("fake S3 transport has %d unconsumed responses", len(fixture.transport.responses))
		}
	})

	return fixture
}

func (f *s3StorageServiceFixture) expectResponse(statusCode int, body string) {
	f.transport.responses = append(f.transport.responses, fakeS3Response{statusCode: statusCode, body: body})
}

func TestS3StorageService_GetObject(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, "hello s3 object")
	ctx := context.Background()

	// WHEN
	body, err := fixture.service.GetObject(ctx, testBucket, testKey)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, body)

	data, readErr := io.ReadAll(body)
	require.NoError(t, readErr)
	assert.Equal(t, "hello s3 object", string(data))
	assert.NoError(t, body.Close())

	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodGet, fixture.transport.requests[0].method)
	assert.Equal(t, "/"+testBucket+"/"+testKey, fixture.transport.requests[0].path)
}

func TestS3StorageService_GetObjectError(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusNotFound, noSuchKeyErrorXML)
	ctx := context.Background()

	// WHEN
	body, err := fixture.service.GetObject(ctx, testBucket, testKey)

	// THEN
	require.Error(t, err)
	assert.Contains(t, err.Error(), "s3 get object:")
	assert.Contains(t, err.Error(), "NoSuchKey")
	assert.Nil(t, body)
}

func TestS3StorageService_PutObject(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, "")
	ctx := context.Background()

	// WHEN
	err := fixture.service.PutObject(ctx, testBucket, testKey, strings.NewReader("payload-bytes"), "text/plain")

	// THEN
	require.NoError(t, err)
	require.NoError(t, fixture.transport.readErr)
	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodPut, fixture.transport.requests[0].method)
	assert.Equal(t, "/"+testBucket+"/"+testKey, fixture.transport.requests[0].path)
	assert.Equal(t, "text/plain", fixture.transport.requests[0].header.Get("Content-Type"))
	assert.Contains(t, fixture.transport.requests[0].body, "payload-bytes")
}

func TestS3StorageService_PutObjectError(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusForbidden, accessDeniedErrorXML)
	ctx := context.Background()

	// WHEN
	err := fixture.service.PutObject(ctx, testBucket, testKey, strings.NewReader("payload-bytes"), "text/plain")

	// THEN
	require.Error(t, err)
	assert.Contains(t, err.Error(), "AccessDenied")
}

func TestS3StorageService_PutObjectWithCacheControl(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		cacheControl     string
		wantCacheControl string
	}{
		{
			name:             "sends cache control header when set",
			cacheControl:     "no-store",
			wantCacheControl: "no-store",
		},
		{
			name:         "omits cache control header when empty",
			cacheControl: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newS3StorageServiceFixture(t)
			fixture.expectResponse(http.StatusOK, "")
			ctx := context.Background()

			// WHEN
			err := fixture.service.PutObjectWithCacheControl(ctx, testBucket, testKey, strings.NewReader("payload-bytes"), "image/webp", tc.cacheControl)

			// THEN
			require.NoError(t, err)
			require.NoError(t, fixture.transport.readErr)
			require.Len(t, fixture.transport.requests, 1)
			assert.Equal(t, http.MethodPut, fixture.transport.requests[0].method)
			assert.Equal(t, "/"+testBucket+"/"+testKey, fixture.transport.requests[0].path)
			assert.Equal(t, "image/webp", fixture.transport.requests[0].header.Get("Content-Type"))
			assert.Equal(t, tc.wantCacheControl, fixture.transport.requests[0].header.Get("Cache-Control"))
			assert.Contains(t, fixture.transport.requests[0].body, "payload-bytes")
		})
	}
}

func TestS3StorageService_DeleteObject(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusNoContent, "")
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObject(ctx, testBucket, testKey)

	// THEN
	require.NoError(t, err)
	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodDelete, fixture.transport.requests[0].method)
	assert.Equal(t, "/"+testBucket+"/"+testKey, fixture.transport.requests[0].path)
}

func TestS3StorageService_DeleteObjectError(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusForbidden, accessDeniedErrorXML)
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObject(ctx, testBucket, testKey)

	// THEN
	require.Error(t, err)
	assert.Contains(t, err.Error(), "AccessDenied")
}

func TestS3StorageService_CopyObject(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, copyObjectResultXML)
	ctx := context.Background()

	// WHEN
	err := fixture.service.CopyObject(ctx, testBucket, "source.webp", "destination.webp")

	// THEN
	require.NoError(t, err)
	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodPut, fixture.transport.requests[0].method)
	assert.Equal(t, "/"+testBucket+"/destination.webp", fixture.transport.requests[0].path)
	assert.Equal(t, testBucket+"/source.webp", fixture.transport.requests[0].header.Get("X-Amz-Copy-Source"))
}

func TestS3StorageService_DeleteObjects(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, deleteResultXML)
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObjects(ctx, testBucket, []string{"a.txt", "b.txt"})

	// THEN
	require.NoError(t, err)
	require.NoError(t, fixture.transport.readErr)
	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodPost, fixture.transport.requests[0].method)
	assert.Equal(t, "/"+testBucket, fixture.transport.requests[0].path)
	assert.True(t, fixture.transport.requests[0].query.Has("delete"))
	assert.Contains(t, fixture.transport.requests[0].body, "<Key>a.txt</Key>")
	assert.Contains(t, fixture.transport.requests[0].body, "<Key>b.txt</Key>")
	assert.Contains(t, fixture.transport.requests[0].body, "<Quiet>true</Quiet>")
}

func TestS3StorageService_DeleteObjectsEmptyKeys(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObjects(ctx, testBucket, nil)

	// THEN
	require.NoError(t, err)
	assert.Empty(t, fixture.transport.requests)
}

func TestS3StorageService_DeleteObjectsError(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusForbidden, accessDeniedErrorXML)
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObjects(ctx, testBucket, []string{"a.txt"})

	// THEN
	require.Error(t, err)
	assert.Contains(t, err.Error(), "AccessDenied")
}

func TestS3StorageService_ListObjects(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>2</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated><Contents><Key>prefix/a.txt</Key><LastModified>2024-01-02T15:04:05.000Z</LastModified></Contents><Contents><Key>prefix/b.txt</Key><LastModified>2024-01-03T15:04:05.000Z</LastModified></Contents></ListBucketResult>`)
	ctx := context.Background()

	visited := make([]types.StorageObject, 0)

	// WHEN
	err := fixture.service.ListObjects(ctx, testBucket, "prefix/", func(objects []types.StorageObject) error {
		visited = append(visited, objects...)
		return nil
	})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []types.StorageObject{
		{Key: "prefix/a.txt", LastModified: time.Date(2024, time.January, 2, 15, 4, 5, 0, time.UTC)},
		{Key: "prefix/b.txt", LastModified: time.Date(2024, time.January, 3, 15, 4, 5, 0, time.UTC)},
	}, visited)

	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodGet, fixture.transport.requests[0].method)
	assert.Equal(t, "/"+testBucket, fixture.transport.requests[0].path)
	assert.Equal(t, "prefix/", fixture.transport.requests[0].query.Get("prefix"))
}

func TestS3StorageService_ListObjectsEmptyPage(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>0</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated></ListBucketResult>`)
	ctx := context.Background()

	visited := false

	// WHEN
	err := fixture.service.ListObjects(ctx, testBucket, "prefix/", func(objects []types.StorageObject) error {
		visited = true
		return nil
	})

	// THEN
	require.NoError(t, err)
	assert.False(t, visited)
}

func TestS3StorageService_ListObjectsMultiplePages(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>1</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>true</IsTruncated><Contents><Key>prefix/a.txt</Key><LastModified>2024-01-02T15:04:05.000Z</LastModified></Contents><NextContinuationToken>token-1</NextContinuationToken></ListBucketResult>`)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>2</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated><Contents><Key>prefix/b.txt</Key><LastModified>2024-01-03T15:04:05.000Z</LastModified></Contents><Contents><Key>prefix/c.txt</Key><LastModified>2024-01-04T15:04:05.000Z</LastModified></Contents></ListBucketResult>`)
	ctx := context.Background()

	visited := make([]types.StorageObject, 0)

	// WHEN
	err := fixture.service.ListObjects(ctx, testBucket, "prefix/", func(objects []types.StorageObject) error {
		visited = append(visited, objects...)
		return nil
	})

	// THEN
	require.NoError(t, err)
	assert.Equal(t, []types.StorageObject{
		{Key: "prefix/a.txt", LastModified: time.Date(2024, time.January, 2, 15, 4, 5, 0, time.UTC)},
		{Key: "prefix/b.txt", LastModified: time.Date(2024, time.January, 3, 15, 4, 5, 0, time.UTC)},
		{Key: "prefix/c.txt", LastModified: time.Date(2024, time.January, 4, 15, 4, 5, 0, time.UTC)},
	}, visited)

	require.Len(t, fixture.transport.requests, 2)
	assert.Equal(t, "token-1", fixture.transport.requests[1].query.Get("continuation-token"))
}

func TestS3StorageService_ListObjectsPageError(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusInternalServerError, internalErrorXML)
	ctx := context.Background()

	visited := false

	// WHEN
	err := fixture.service.ListObjects(ctx, testBucket, "prefix/", func(objects []types.StorageObject) error {
		visited = true
		return nil
	})

	// THEN
	require.Error(t, err)
	assert.Contains(t, err.Error(), "InternalError")
	assert.False(t, visited)
}

func TestS3StorageService_ListObjectsVisitError(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>1</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated><Contents><Key>prefix/a.txt</Key><LastModified>2024-01-02T15:04:05.000Z</LastModified></Contents></ListBucketResult>`)
	ctx := context.Background()

	errVisit := errors.New("visit failed")

	// WHEN
	err := fixture.service.ListObjects(ctx, testBucket, "prefix/", func(objects []types.StorageObject) error {
		return errVisit
	})

	// THEN
	require.ErrorIs(t, err, errVisit)
}

func TestS3StorageService_DeleteObjectsByPrefix(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>2</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated><Contents><Key>prefix/a.txt</Key><LastModified>2024-01-02T15:04:05.000Z</LastModified></Contents><Contents><Key>prefix/b.txt</Key><LastModified>2024-01-03T15:04:05.000Z</LastModified></Contents></ListBucketResult>`)
	fixture.expectResponse(http.StatusOK, deleteResultXML)
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObjectsByPrefix(ctx, testBucket, "prefix/")

	// THEN
	require.NoError(t, err)
	require.NoError(t, fixture.transport.readErr)
	require.Len(t, fixture.transport.requests, 2)
	assert.Equal(t, http.MethodGet, fixture.transport.requests[0].method)
	assert.Equal(t, http.MethodPost, fixture.transport.requests[1].method)
	assert.Contains(t, fixture.transport.requests[1].body, "<Key>prefix/a.txt</Key>")
	assert.Contains(t, fixture.transport.requests[1].body, "<Key>prefix/b.txt</Key>")
}

func TestS3StorageService_DeleteObjectsByPrefixNoObjects(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newS3StorageServiceFixture(t)
	fixture.expectResponse(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>test-bucket</Name><Prefix>prefix/</Prefix><KeyCount>0</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated></ListBucketResult>`)
	ctx := context.Background()

	// WHEN
	err := fixture.service.DeleteObjectsByPrefix(ctx, testBucket, "prefix/")

	// THEN
	require.NoError(t, err)
	require.Len(t, fixture.transport.requests, 1)
	assert.Equal(t, http.MethodGet, fixture.transport.requests[0].method)
}
