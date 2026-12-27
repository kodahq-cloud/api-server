package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/infrastructure/config"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

// S3Presigner generates AWS SigV4 presigned GET URLs for any S3-compatible object storage
// (AWS S3, Cloudflare R2, MinIO, DigitalOcean Spaces, Wasabi, etc.).
type S3Presigner struct {
	endpoint        string
	region          string
	bucket          string
	accessKeyID     string
	secretAccessKey string
	usePathStyle    bool
	defaultExpiry   time.Duration
	nowFunc         func() time.Time
}

// NewS3Presigner constructs an S3Presigner from application config.
func NewS3Presigner(cfg *config.Config) ports.ObjectStorage {
	region := strings.TrimSpace(cfg.S3Region)
	if region == "" {
		region = "us-east-1"
	}
	expiry := cfg.S3PresignExpiry
	if expiry <= 0 {
		expiry = 15 * time.Minute
	}
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.S3Endpoint), "/")
	if endpoint != "" && !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "https://" + endpoint
	}

	return &S3Presigner{
		endpoint:        endpoint,
		region:          region,
		bucket:          strings.TrimSpace(cfg.S3Bucket),
		accessKeyID:     strings.TrimSpace(cfg.S3AccessKeyID),
		secretAccessKey: strings.TrimSpace(cfg.S3SecretAccessKey),
		usePathStyle:    cfg.S3UsePathStyle,
		defaultExpiry:   expiry,
		nowFunc:         time.Now,
	}
}

func (s *S3Presigner) IsConfigured() bool {
	return s.endpoint != "" && s.bucket != "" && s.accessKeyID != "" && s.secretAccessKey != ""
}

// ResolveDownloadURL converts an S3 object key, s3:// URI, or S3 endpoint URL into a presigned GET URL.
// Non-S3 HTTP(S) URLs are returned unchanged.
func (s *S3Presigner) ResolveDownloadURL(ctx context.Context, rawURL string, expiry time.Duration) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || !s.IsConfigured() {
		return trimmed, nil
	}

	key, bucketOverride, isS3 := s.extractS3Key(trimmed)
	if !isS3 {
		return trimmed, nil
	}

	return s.presignGetObject(ctx, bucketOverride, key, expiry)
}

func (s *S3Presigner) PresignGetObject(ctx context.Context, objectKey string, expiry time.Duration) (string, error) {
	return s.presignRequest(ctx, http.MethodGet, s.bucket, objectKey, expiry)
}

func (s *S3Presigner) DeleteObject(ctx context.Context, rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || !s.IsConfigured() {
		return nil
	}

	key, bucketOverride, isS3 := s.extractS3Key(trimmed)
	if !isS3 {
		return nil
	}

	deleteURL, err := s.presignRequest(ctx, http.MethodDelete, bucketOverride, key, 2*time.Minute)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, deleteURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create s3 delete request: %w", err)
	}

	client := utils.NewOutboundHTTPClient(30 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to delete s3 object %q: %w", key, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("s3 delete object %q failed with status %d: %s", key, resp.StatusCode, strings.TrimSpace(string(body)))
}

func (s *S3Presigner) presignGetObject(ctx context.Context, bucket, objectKey string, expiry time.Duration) (string, error) {
	return s.presignRequest(ctx, http.MethodGet, bucket, objectKey, expiry)
}

func (s *S3Presigner) presignRequest(_ context.Context, method, bucket, objectKey string, expiry time.Duration) (string, error) {
	if !s.IsConfigured() {
		return "", fmt.Errorf("s3 storage is not configured")
	}
	if bucket == "" {
		bucket = s.bucket
	}
	key := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	if key == "" {
		return "", fmt.Errorf("s3 object key is required")
	}

	if expiry <= 0 {
		expiry = s.defaultExpiry
	}
	expiresSec := int64(expiry.Seconds())
	if expiresSec < 1 {
		expiresSec = 1
	}
	if expiresSec > 604800 {
		expiresSec = 604800 // AWS SigV4 max 7 days
	}

	parsedEndpoint, err := url.Parse(s.endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid s3 endpoint: %w", err)
	}

	host := parsedEndpoint.Host
	basePath := strings.TrimRight(parsedEndpoint.Path, "/")
	var canonicalURI string
	if s.usePathStyle {
		canonicalURI = basePath + "/" + awsURIEscape(bucket, false) + "/" + awsURIEscape(key, true)
	} else {
		host = bucket + "." + host
		canonicalURI = basePath + "/" + awsURIEscape(key, true)
	}

	now := s.nowFunc().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)

	queryParams := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    s.accessKeyID + "/" + credentialScope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.FormatInt(expiresSec, 10),
		"X-Amz-SignedHeaders": "host",
	}

	canonicalQuery := buildCanonicalQuery(queryParams)
	canonicalHeaders := "host:" + host + "\n"
	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	hashedCanonicalRequest := sha256Hex(canonicalRequest)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		hashedCanonicalRequest,
	}, "\n")

	signingKey := deriveSigningKey(s.secretAccessKey, dateStamp, s.region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	finalQuery := canonicalQuery + "&X-Amz-Signature=" + signature
	return fmt.Sprintf("%s://%s%s?%s", parsedEndpoint.Scheme, host, canonicalURI, finalQuery), nil
}

func (s *S3Presigner) extractS3Key(raw string) (key string, bucket string, ok bool) {
	if strings.HasPrefix(raw, "s3://") {
		withoutScheme := strings.TrimPrefix(raw, "s3://")
		parts := strings.SplitN(withoutScheme, "/", 2)
		if len(parts) == 2 && parts[1] != "" {
			return parts[1], parts[0], true
		}
		return "", "", false
	}

	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return strings.TrimLeft(raw, "/"), s.bucket, true
	}

	parsedRaw, err := url.Parse(raw)
	if err != nil {
		return "", "", false
	}
	parsedEndpoint, err := url.Parse(s.endpoint)
	if err != nil {
		return "", "", false
	}

	if strings.EqualFold(parsedRaw.Host, parsedEndpoint.Host) {
		path := strings.TrimLeft(parsedRaw.Path, "/")
		endpointPath := strings.Trim(parsedEndpoint.Path, "/")
		if endpointPath != "" && strings.HasPrefix(path, endpointPath+"/") {
			path = strings.TrimPrefix(path, endpointPath+"/")
		}
		if strings.HasPrefix(path, s.bucket+"/") {
			return strings.TrimPrefix(path, s.bucket+"/"), s.bucket, true
		}
	}

	if strings.EqualFold(parsedRaw.Host, s.bucket+"."+parsedEndpoint.Host) {
		path := strings.TrimLeft(parsedRaw.Path, "/")
		if path != "" {
			return path, s.bucket, true
		}
	}

	return "", "", false
}

func buildCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, awsURIEscape(k, false)+"="+awsURIEscape(params[k], false))
	}
	return strings.Join(parts, "&")
}

func awsURIEscape(input string, encodeSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(input); i++ {
		c := input[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else if c == '/' && encodeSlash {
			b.WriteByte('/')
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func sha256Hex(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func deriveSigningKey(secretKey, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}
