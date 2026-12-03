package fasit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nais/naistrix"
)

const (
	DefaultAPIURL      = "https://fasit-api.nais.io"
	zitadelIssuer      = "https://auth.nais.io"
	zitadelClientID    = "402304919865950692"
	zitadelProjectID   = "402304919748510180"
	zitadelOrgID       = "317951837904844091"
	callbackListenAddr = "127.0.0.1:8866"
	callbackRedirect   = "http://localhost:8866/callback"
	tokenRefreshLeeway = time.Minute
	loginTimeout       = 2 * time.Minute
)

var zitadelScopes = strings.Join([]string{
	"openid",
	"profile",
	"email",
	"offline_access",
	"urn:zitadel:iam:user:resourceowner",
	"urn:zitadel:iam:org:id:" + zitadelOrgID,
	"urn:zitadel:iam:org:project:id:" + zitadelProjectID + ":aud",
}, " ")

type StoredToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	ExpiresAt    time.Time `json:"expires_at"`
	Issuer       string    `json:"issuer"`
}

func (t *StoredToken) Valid(now time.Time) bool {
	return t != nil && t.AccessToken != "" && now.Add(tokenRefreshLeeway).Before(t.ExpiresAt)
}

type AuthStatus struct {
	Authenticated   bool
	Issuer          string
	Actor           string
	ExpiresAt       time.Time
	HasRefreshToken bool
	Expired         bool
}

type Authenticator struct {
	issuer     string
	clientID   string
	tokenPath  string
	httpClient *http.Client
	now        func() time.Time
	openURL    func(context.Context, string) error
}

func NewAuthenticator() (*Authenticator, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}
	return &Authenticator{
		issuer:     zitadelIssuer,
		clientID:   zitadelClientID,
		tokenPath:  filepath.Join(cfgDir, "narc", "fasit-token.json"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
		now:        time.Now,
		openURL:    openBrowser,
	}, nil
}

func (a *Authenticator) LoadToken() (*StoredToken, error) {
	data, err := os.ReadFile(a.tokenPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read stored token: %w", err)
	}
	var tok StoredToken
	if err := json.Unmarshal(data, &tok); err != nil {
		return nil, fmt.Errorf("parse stored token: %w", err)
	}
	return &tok, nil
}

func (a *Authenticator) SaveToken(tok *StoredToken) error {
	dir := filepath.Dir(a.tokenPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(tok, "", "  ") // #nosec G117 -- persisting OAuth token to 0600 user config file
	if err != nil {
		return fmt.Errorf("encode token: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "fasit-token-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp token file: %w", err)
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write token file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close token file: %w", err)
	}
	if err := os.Rename(tmpPath, a.tokenPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("save token file: %w", err)
	}
	return nil
}

func (a *Authenticator) Logout() error {
	if err := os.Remove(a.tokenPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stored token: %w", err)
	}
	return nil
}

func (a *Authenticator) Status() (*AuthStatus, error) {
	tok, err := a.LoadToken()
	if err != nil {
		return nil, err
	}
	if tok == nil || tok.AccessToken == "" {
		return &AuthStatus{Authenticated: false, Issuer: a.issuer}, nil
	}
	now := a.now()
	return &AuthStatus{
		Authenticated:   true,
		Issuer:          tok.Issuer,
		Actor:           jwtActor(tok.AccessToken),
		ExpiresAt:       tok.ExpiresAt,
		HasRefreshToken: tok.RefreshToken != "",
		Expired:         !now.Before(tok.ExpiresAt),
	}, nil
}

// AccessToken returns a valid Zitadel access token, refreshing silently when
// needed. When unauthenticated and interactive is true, it initiates a PKCE
// browser login; when interactive is false, it returns an actionable error.
func (a *Authenticator) AccessToken(ctx context.Context, interactive, forceRefresh bool, diag io.Writer) (string, error) {
	tok, err := a.LoadToken()
	if err != nil {
		return "", err
	}

	if !forceRefresh && tok.Valid(a.now()) {
		return tok.AccessToken, nil
	}

	if tok != nil && tok.RefreshToken != "" {
		refreshed, err := a.refreshToken(ctx, tok.RefreshToken)
		if err == nil {
			if saveErr := a.SaveToken(refreshed); saveErr != nil {
				return "", saveErr
			}
			return refreshed.AccessToken, nil
		}
		if diag != nil {
			_, _ = fmt.Fprintf(diag, "Fasit token refresh failed (%v); re-authentication required.\n", err)
		}
	}

	if !interactive {
		return "", naistrix.Errorf("Not authenticated with Fasit. Run 'narc fasit auth login' first.")
	}

	if diag != nil {
		_, _ = fmt.Fprintln(diag, "Opening browser for Fasit Zitadel login...")
	}
	newTok, err := a.Login(ctx)
	if err != nil {
		return "", err
	}
	return newTok.AccessToken, nil
}

func (a *Authenticator) Login(ctx context.Context) (*StoredToken, error) {
	verifier, err := randomBase64URL(32)
	if err != nil {
		return nil, fmt.Errorf("generate pkce verifier: %w", err)
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	state, err := randomBase64URL(16)
	if err != nil {
		return nil, fmt.Errorf("generate oauth state: %w", err)
	}

	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", callbackListenAddr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s for login callback: %w", callbackListenAddr, err)
	}
	defer func() { _ = listener.Close() }()

	type callbackResult struct {
		code string
		err  error
	}
	resCh := make(chan callbackResult, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if q.Get("state") != state {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, "State mismatch.")
			return
		}
		if errCode := q.Get("error"); errCode != "" {
			desc := q.Get("error_description")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, "Login failed. Check the terminal for details.")
			select {
			case resCh <- callbackResult{err: fmt.Errorf("oidc login error: %s %s", errCode, desc)}:
			default:
			}
			return
		}
		code := q.Get("code")
		if code == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintln(w, "Missing authorization code.")
			select {
			case resCh <- callbackResult{err: fmt.Errorf("missing authorization code")}:
			default:
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, "Login succeeded. You can close this tab and return to the terminal.")
		select {
		case resCh <- callbackResult{code: code}:
		default:
		}
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.Serve(listener)
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	authURL, err := url.Parse(a.issuer + "/oauth/v2/authorize")
	if err != nil {
		return nil, fmt.Errorf("build authorize url: %w", err)
	}
	q := authURL.Query()
	q.Set("client_id", a.clientID)
	q.Set("redirect_uri", callbackRedirect)
	q.Set("response_type", "code")
	q.Set("prompt", "select_account")
	q.Set("scope", zitadelScopes)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	authURL.RawQuery = q.Encode()

	if err := a.openURL(ctx, authURL.String()); err != nil {
		return nil, fmt.Errorf("open browser for login (%s): %w", authURL.String(), err)
	}

	loginCtx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()

	var code string
	select {
	case <-loginCtx.Done():
		return nil, fmt.Errorf("login timed out or canceled: %w", loginCtx.Err())
	case res := <-resCh:
		if res.err != nil {
			return nil, res.err
		}
		code = res.code
	}

	tok, err := a.exchangeCode(ctx, code, verifier)
	if err != nil {
		return nil, err
	}
	if err := a.SaveToken(tok); err != nil {
		return nil, err
	}
	return tok, nil
}

func (a *Authenticator) exchangeCode(ctx context.Context, code, verifier string) (*StoredToken, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {a.clientID},
		"code":          {code},
		"redirect_uri":  {callbackRedirect},
		"code_verifier": {verifier},
	}
	return a.postTokenForm(ctx, form)
}

func (a *Authenticator) refreshToken(ctx context.Context, refreshToken string) (*StoredToken, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {a.clientID},
		"refresh_token": {refreshToken},
		"scope":         {zitadelScopes},
	}
	tok, err := a.postTokenForm(ctx, form)
	if err != nil {
		return nil, err
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = refreshToken
	}
	return tok, nil
}

func (a *Authenticator) postTokenForm(ctx context.Context, form url.Values) (*StoredToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.issuer+"/oauth/v2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token endpoint returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse token response: %w", err)
	}
	if parsed.AccessToken == "" {
		return nil, fmt.Errorf("token response missing access_token")
	}

	expiresAt := a.now().Add(time.Duration(parsed.ExpiresIn) * time.Second)
	if jwtExp := jwtExpiry(parsed.AccessToken); !jwtExp.IsZero() {
		expiresAt = jwtExp
	}

	return &StoredToken{
		AccessToken:  parsed.AccessToken,
		RefreshToken: parsed.RefreshToken,
		ExpiresAt:    expiresAt,
		Issuer:       a.issuer,
	}, nil
}

func randomBase64URL(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func parseJWTPayload(raw string) map[string]any {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil
	}
	return claims
}

func jwtExpiry(raw string) time.Time {
	claims := parseJWTPayload(raw)
	if exp, ok := claims["exp"].(float64); ok && exp > 0 {
		return time.Unix(int64(exp), 0)
	}
	return time.Time{}
}

func jwtActor(raw string) string {
	claims := parseJWTPayload(raw)
	if email, ok := claims["email"].(string); ok && email != "" {
		return email
	}
	if sub, ok := claims["sub"].(string); ok && sub != "" {
		return "zitadel:" + sub
	}
	return ""
}

func openBrowser(ctx context.Context, rawURL string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", rawURL)
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", rawURL)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintf(os.Stderr, "Unable to open browser automatically (%v); open this URL manually:\n%s\n", err, rawURL)
		}
	}()
	return nil
}
