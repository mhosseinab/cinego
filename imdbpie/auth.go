// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie, Copyright 2017 Richard O'Dwyer.
// SPDX-License-Identifier: Apache-2.0

package imdbpie

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type temporaryCredentials struct {
	AccessKeyID         string `json:"accessKeyId"`
	SecretAccessKey     string `json:"secretAccessKey"`
	SessionToken        string `json:"sessionToken"`
	ExpirationTimeStamp string `json:"expirationTimeStamp"`
}

func (c temporaryCredentials) valid(now time.Time) bool {
	exp, err := time.Parse(time.RFC3339Nano, c.ExpirationTimeStamp)
	return err == nil && c.AccessKeyID != "" && c.SecretAccessKey != "" && c.SessionToken != "" && !strings.ContainsAny(c.AccessKeyID+c.SessionToken, "\r\n") && !exp.Before(now.Add(time.Minute))
}

type credentialFile struct {
	Version     int                  `json:"version"`
	Scope       string               `json:"scope"`
	Credentials temporaryCredentials `json:"credentials"`
}

func (c *Client) credentialScope() string {
	sum := sha256.Sum256([]byte(c.config.BaseURL + "\x00" + c.config.AppKey))
	return hex.EncodeToString(sum[:])
}

func (c *Client) getCredentials(ctx context.Context) (temporaryCredentials, error) {
	select {
	case <-ctx.Done():
		return temporaryCredentials{}, ctx.Err()
	case <-c.authGate:
	}
	defer func() { c.authGate <- struct{}{} }()
	if c.credentials != nil && c.credentials.valid(c.now()) {
		return *c.credentials, nil
	}
	if cached, ok := c.readCredentials(); ok {
		c.credentials = &cached
		return cached, nil
	}
	body, _ := json.Marshal(map[string]string{"appKey": c.config.AppKey})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.config.BaseURL+"/authentication/credentials/temporary/ios82", bytes.NewReader(body))
	if err != nil {
		return temporaryCredentials{}, invalidInput("could not construct credential request")
	}
	req.Header.Set("User-Agent", c.config.UserAgent)
	req.Header.Set("Content-Type", "application/json")
	data, err := c.do(req, true)
	if err != nil {
		return temporaryCredentials{}, err
	}
	var response struct {
		Resource temporaryCredentials `json:"resource"`
	}
	if err = json.Unmarshal(data, &response); err != nil || !response.Resource.valid(c.now()) {
		return temporaryCredentials{}, &APIError{Code: "authentication_error", Message: "IMDb returned missing, invalid, or expired temporary credentials"}
	}
	c.credentials = &response.Resource
	// Persistence is an optimization. A read-only cache must not invalidate an
	// otherwise successful request. Writes always use a private, atomic file.
	_ = c.writeCredentials(response.Resource)
	return response.Resource, nil
}

func (c *Client) readCredentials() (temporaryCredentials, bool) {
	var empty temporaryCredentials
	if c.config.CredentialsFile == "" {
		return empty, false
	}
	info, err := os.Lstat(c.config.CredentialsFile)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return empty, false
	}
	f, err := os.Open(c.config.CredentialsFile)
	if err != nil {
		return empty, false
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return empty, false
	}
	data, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(data) > 16384 {
		return empty, false
	}
	var stored credentialFile
	if json.Unmarshal(data, &stored) != nil || stored.Version != 1 || stored.Scope != c.credentialScope() || !stored.Credentials.valid(c.now()) {
		return empty, false
	}
	return stored.Credentials, true
}

func (c *Client) writeCredentials(creds temporaryCredentials) error {
	if c.config.CredentialsFile == "" {
		return nil
	}
	dir := filepath.Dir(c.config.CredentialsFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(credentialFile{Version: 1, Scope: c.credentialScope(), Credentials: creds})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".imdbpie-credentials-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	if err = f.Chmod(0600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, c.config.CredentialsFile)
}

// ClearCachedCredentials clears memory and removes this client's credential
// cache file. It does not expose credential values.
func (c *Client) ClearCachedCredentials() error {
	return c.clearCachedCredentials(context.Background())
}

func (c *Client) clearCachedCredentials(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.authGate:
	}
	defer func() { c.authGate <- struct{}{} }()
	c.credentials = nil
	if c.config.CredentialsFile == "" {
		return nil
	}
	err := os.Remove(c.config.CredentialsFile)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return &APIError{Code: "cache_error", Message: "could not remove temporary credential cache", cause: err}
	}
	return nil
}

// AWS Signature Version 4, with the same service and region as upstream's
// botocore signer. User-Agent and Accept-Language are intentionally not signed.
func signV4(req *http.Request, creds temporaryCredentials, now time.Time, service, region string) {
	now = now.UTC()
	timestamp := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("X-Amz-Date", timestamp)
	if creds.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", creds.SessionToken)
	}
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	headers := map[string]string{"host": host, "x-amz-date": timestamp}
	if creds.SessionToken != "" {
		headers["x-amz-security-token"] = creds.SessionToken
	}
	if contentType := req.Header.Get("Content-Type"); contentType != "" {
		headers["content-type"] = contentType
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var canonicalHeaders strings.Builder
	for _, k := range keys {
		canonicalHeaders.WriteString(k + ":" + strings.Join(strings.Fields(headers[k]), " ") + "\n")
	}
	uri := req.URL.EscapedPath()
	if uri == "" {
		uri = "/"
	}
	trailing := strings.HasSuffix(uri, "/")
	uri = path.Clean(uri)
	if trailing && uri != "/" {
		uri += "/"
	}
	// SigV4's generic (non-S3) path normalization double-encodes existing %.
	uri = escapePath(uri)
	payloadHash := sha256.Sum256(nil)
	canonical := strings.Join([]string{req.Method, uri, canonicalQuery(req.URL.Query()), canonicalHeaders.String(), strings.Join(keys, ";"), hex.EncodeToString(payloadHash[:])}, "\n")
	canonicalHash := sha256.Sum256([]byte(canonical))
	scope := date + "/" + region + "/" + service + "/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + timestamp + "\n" + scope + "\n" + hex.EncodeToString(canonicalHash[:])
	dateKey := hmacSHA256([]byte("AWS4"+creds.SecretAccessKey), date)
	regionKey := hmacSHA256(dateKey, region)
	serviceKey := hmacSHA256(regionKey, service)
	signingKey := hmacSHA256(serviceKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, toSign))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", creds.AccessKeyID, scope, strings.Join(keys, ";"), signature))
}

func hmacSHA256(key []byte, value string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(value))
	return h.Sum(nil)
}

func canonicalQuery(values url.Values) string {
	var pairs []string
	for k, vs := range values {
		for _, v := range vs {
			pairs = append(pairs, awsEscape(k)+"="+awsEscape(v))
		}
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "&")
}

func awsEscape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
func escapePath(s string) string {
	parts := strings.Split(s, "/")
	for i := range parts {
		parts[i] = awsEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
