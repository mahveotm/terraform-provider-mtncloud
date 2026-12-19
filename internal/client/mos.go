package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// MOS is intentionally separate from the console storage registration API.
// Never use the console transport (it may disable TLS verification) or token.
type MOS struct {
	Endpoint, Source, Owner string
	s                       *s3.Client
	owned                   map[string]bool
}

// Share Cypher discovery briefly within one provider and console session.
// Every operation still reads the current signed bucket inventory.
type mosCache struct {
	gate     chan struct{}
	until    time.Time
	identity [32]byte
	client   *MOS
}

func (c *Client) MOS(ctx context.Context) (*MOS, error) {
	endpoint := strings.TrimSuffix(strings.TrimSpace(os.Getenv("MTN_MOS_ENDPOINT")), "/")
	access, secret := os.Getenv("MTN_MOS_ACCESS_KEY"), os.Getenv("MTN_MOS_SECRET_KEY")
	var m *MOS
	var err error
	if access == "" && secret == "" {
		m, err = c.cypherMOS(ctx, endpoint)
	} else {
		m, err = c.newMOS(ctx, endpoint, access, secret)
	}
	if err != nil || m == nil {
		return nil, err
	}
	return m, m.inventory(ctx)
}

func (c *Client) cypherMOS(ctx context.Context, endpoint string) (*MOS, error) {
	cache := c.mos
	select {
	case cache.gate <- struct{}{}:
		defer func() { <-cache.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	token, err := c.accessToken(ctx, "")
	if err != nil {
		return nil, err
	}
	id := sha256.Sum256([]byte(token))
	if cache.client != nil && cache.identity == id && cache.client.Endpoint == endpoint && time.Now().Before(cache.until) {
		copyClient := *cache.client
		return &copyClient, nil
	}
	m, err := c.newMOS(ctx, endpoint, "", "")
	if err != nil || m == nil {
		return nil, err
	}
	current, err := c.accessToken(ctx, "")
	if err != nil || token != current {
		return nil, errors.New("console session changed during MOS discovery, retry")
	}
	cached := *m
	cache.client = &cached
	cache.identity = id
	cache.until = time.Now().Add(30 * time.Second)
	return m, nil
}

func (c *Client) newMOS(ctx context.Context, endpoint, access, secret string) (*MOS, error) {
	source := "environment"
	if access == "" && secret == "" {
		source = "cypher"
		prefix, err := c.mosPrefix(ctx)
		if err != nil {
			return nil, err
		}
		if prefix == "" {
			return nil, nil
		}
		// An operator must pin the destination independently of Cypher metadata.
		if endpoint == "" {
			return nil, errors.New("set MTN_MOS_ENDPOINT to the trusted HTTPS endpoint for this MOS account")
		}
		if !c.verifiedHTTPS() || ValidateSecretKey(prefix) != nil {
			return nil, errors.New("MOS credentials require a verified HTTPS console and valid Cypher path")
		}
		read := func(suffix string) (string, error) {
			v, e := c.GetCypher(ctx, prefix+suffix)
			if e != nil {
				return "", fmt.Errorf("cannot read MOS Cypher entry (%s)", optionalReadIssue(e))
			}
			if v.Cypher.ItemKey != "secret/"+prefix+suffix {
				return "", errors.New("cannot verify MOS Cypher entry")
			}
			return strings.TrimSpace(v.Value), nil
		}
		matched := false
		for _, suffix := range []string{"public_endpoint_url", "private_endpoint_url"} {
			v, e := read(suffix)
			if e == nil && strings.TrimSuffix(v, "/") == endpoint {
				matched = true
				break
			}
		}
		if !matched {
			return nil, errors.New("MTN_MOS_ENDPOINT must match a verified endpoint in the same Cypher group")
		}
		access, err = read("access_key")
		if err != nil {
			return nil, err
		}
		secret, err = read("secret_key")
		if err != nil {
			return nil, err
		}
	}
	if access == "" || secret == "" {
		return nil, errors.New("both MOS access and secret keys are required")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || endpoint != "https://"+u.Host {
		return nil, errors.New("MTN_MOS_ENDPOINT must be an HTTPS origin without credentials, path, query or fragment")
	}
	hc := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	m := &MOS{Endpoint: endpoint, Source: source, s: s3.New(s3.Options{
		Region: "us-east-1", BaseEndpoint: &endpoint, UsePathStyle: true, HTTPClient: hc,
		Credentials: credentials.NewStaticCredentialsProvider(access, secret, ""),
		Retryer:     aws.NopRetryer{}, RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})}
	return m, nil
}

func (m *MOS) inventory(ctx context.Context) error {
	p := s3.NewListBucketsPaginator(m.s, &s3.ListBucketsInput{})
	owned := map[string]bool{}
	seen := map[string]bool{}
	for p.HasMorePages() {
		out, err := p.NextPage(ctx)
		if err != nil {
			return mosError(err)
		}
		if out.Owner == nil || strings.TrimSpace(aws.ToString(out.Owner.ID)) == "" {
			return errors.New("MOS did not confirm a storage owner")
		}
		owner := fmt.Sprintf("%x", sha256.Sum256([]byte(*out.Owner.ID)))
		if m.Owner != "" && owner != m.Owner {
			return errors.New("MOS owner changed during listing")
		}
		m.Owner = owner
		for _, b := range out.Buckets {
			owned[aws.ToString(b.Name)] = true
		}
		token := aws.ToString(out.ContinuationToken)
		if seen[token] {
			return errors.New("repeated MOS inventory page")
		}
		seen[token] = true
	}
	m.owned = owned
	return nil
}

// MTN's catalog workflow drops spaces and ASCII punctuation in tenant names.
func (c *Client) mosPrefix(ctx context.Context) (string, error) {
	me, err := getByID[struct{ Account ObjectRef }](c, ctx, "/whoami", "user")
	if err != nil {
		return "", err
	}
	tenant := strings.ToLower(strings.Map(func(r rune) rune {
		if r <= unicode.MaxASCII && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return -1
		}
		return r
	}, me.Account.Name))
	if tenant == "" {
		return "", errors.New("missing MOS tenant name")
	}
	keys, err := listInventory(c, ctx, "/cypher", "cyphers", func(k *Cypher) int64 { return k.ID })
	if err != nil {
		return "", err
	}
	have := map[string]bool{}
	for _, k := range keys {
		if strings.HasPrefix(k.ItemKey, "secret/MOS-"+tenant+"_") {
			have[k.ItemKey] = true
		}
	}
	var found string
	for key := range have {
		prefix, ok := strings.CutSuffix(key, "_access_key")
		if !ok || !have[prefix+"_secret_key"] {
			continue
		}
		if found != "" {
			return "", errors.New("multiple MOS credential pairs found; explicitly set MTN_MOS_ACCESS_KEY and MTN_MOS_SECRET_KEY")
		}
		found = strings.TrimPrefix(prefix, "secret/") + "_"
		if strings.ContainsAny(found, "/?#%") {
			return "", errors.New("invalid MOS key path")
		}
	}
	return found, nil
}

// SDK errors can include sensitive request details. Return only HTTP status.
func mosError(err error) error {
	if err == nil {
		return nil
	}
	var h *smithyhttp.ResponseError
	if errors.As(err, &h) {
		return fmt.Errorf("MOS request failed (HTTP %d)", h.HTTPStatusCode())
	}
	return errors.New("MOS request failed; check the endpoint, TLS certificate and connectivity")
}

func mosAbsent(err error) bool {
	var h *smithyhttp.ResponseError
	return errors.As(err, &h) && h.HTTPStatusCode() == 404
}

func (m *MOS) Bucket(ctx context.Context, name string) (bool, error) {
	exists, err := m.head(ctx, name)
	if err == nil && exists != m.owned[name] {
		return false, errors.New("MOS bucket visibility and owner inventory disagree, check ownership before retrying")
	}
	return exists, err
}
func (m *MOS) head(ctx context.Context, name string) (bool, error) {
	_, err := m.s.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &name})
	if mosAbsent(err) {
		return false, nil
	}
	return err == nil, mosError(err)
}

func (m *MOS) CreateBucket(ctx context.Context, name string) error {
	exists, err := m.Bucket(ctx, name)
	if err != nil {
		return err
	}
	if exists {
		return errors.New("bucket already exists; import it before managing it")
	}
	_, err = m.s.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &name})
	return mosError(err)
}

func (m *MOS) DeleteBucket(ctx context.Context, name string) error {
	if !m.owned[name] {
		_, err := m.Bucket(ctx, name)
		return err
	}
	// Never enumerate and purge objects. S3 also rejects non-empty buckets atomically.
	out, err := m.s.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &name, MaxKeys: aws.Int32(1)})
	if mosAbsent(err) {
		return nil
	}
	if err != nil {
		return mosError(err)
	}
	if len(out.Contents) > 0 || aws.ToBool(out.IsTruncated) {
		return errors.New("refusing to delete a non-empty MOS bucket")
	}
	_, err = m.s.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: &name})
	if err != nil && !mosAbsent(err) {
		return mosError(err)
	}
	return m.WaitBucket(ctx, name, false)
}

// Bucket metadata may lag a successful create or delete. Never replay a write.
func (m *MOS) WaitBucket(ctx context.Context, name string, want bool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		if err := m.inventory(ctx); err != nil {
			return err
		}
		exists, err := m.head(ctx, name)
		if err != nil {
			return err
		}
		if exists == want && m.owned[name] == want {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("MOS bucket visibility did not converge, refresh before retrying")
		case <-time.After(time.Second):
		}
	}
}
