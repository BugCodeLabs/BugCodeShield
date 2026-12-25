package settings

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"bugcode-shield/internal/auth"
	"bugcode-shield/internal/crypto"
	"bugcode-shield/internal/httputil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool   *pgxpool.Pool
	encKey []byte
}

func New(pool *pgxpool.Pool, encKey []byte) *Service {
	return &Service{pool: pool, encKey: encKey}
}

type View struct {
	GitHubTokenSet   bool   `json:"github_token_set"`
	GitHubTokenHint  string `json:"github_token_hint,omitempty"`
	OpenAIAPIKeySet  bool   `json:"openai_api_key_set"`
	OpenAIAPIKeyHint string `json:"openai_api_key_hint,omitempty"`
	OpenAIBaseURL    string `json:"openai_base_url"`
	OpenAIModel      string `json:"openai_model"`
	AIProvider       string `json:"ai_provider"`
	OllamaBaseURL    string `json:"ollama_base_url"`
	OllamaModel      string `json:"ollama_model"`
	AIReady          bool   `json:"ai_ready"`
}

type row struct {
	githubCipher []byte
	openaiCipher []byte
	baseURL      string
	model        string
	provider     string
	ollamaBase   string
	ollamaModel  string
}

type updateRequest struct {
	GitHubToken       *string `json:"github_token"`
	OpenAIAPIKey      *string `json:"openai_api_key"`
	OpenAIBaseURL     *string `json:"openai_base_url"`
	OpenAIModel       *string `json:"openai_model"`
	ClearGitHubToken  bool    `json:"clear_github_token"`
	ClearOpenAIAPIKey bool    `json:"clear_openai_api_key"`
	AIProvider        *string `json:"ai_provider"`
	OllamaBaseURL     *string `json:"ollama_base_url"`
	OllamaModel       *string `json:"ollama_model"`
}

func (s *Service) Get(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	view, err := s.view(r.Context(), userID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	httputil.JSON(w, http.StatusOK, view)
}

func (s *Service) Update(w http.ResponseWriter, r *http.Request) {
	userID := auth.UserID(r.Context())
	var req updateRequest
	if err := httputil.Decode(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "validation", "Invalid JSON body")
		return
	}
	current, err := s.load(r.Context(), userID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	if req.ClearGitHubToken {
		current.githubCipher = nil
	} else if token := trimPtr(req.GitHubToken); token != "" {
		enc, encErr := crypto.Encrypt(s.encKey, []byte(token))
		if encErr != nil {
			httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
			return
		}
		current.githubCipher = enc
	}
	if req.ClearOpenAIAPIKey {
		current.openaiCipher = nil
	} else if key := trimPtr(req.OpenAIAPIKey); key != "" {
		enc, encErr := crypto.Encrypt(s.encKey, []byte(key))
		if encErr != nil {
			httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
			return
		}
		current.openaiCipher = enc
	}
	if req.OpenAIBaseURL != nil {
		current.baseURL = strings.TrimSpace(*req.OpenAIBaseURL)
	}
	if req.OpenAIModel != nil {
		current.model = strings.TrimSpace(*req.OpenAIModel)
	}
	if req.AIProvider != nil {
		current.provider = strings.TrimSpace(*req.AIProvider)
	}
	if req.OllamaBaseURL != nil {
		current.ollamaBase = strings.TrimRight(strings.TrimSpace(*req.OllamaBaseURL), "/")
	}
	if err := ValidateBaseURL(current.baseURL); err != nil {
		httputil.Error(w, http.StatusBadRequest, "validation", "OpenAI base URL "+err.Error())
		return
	}
	if err := ValidateBaseURL(current.ollamaBase); err != nil {
		httputil.Error(w, http.StatusBadRequest, "validation", "Ollama base URL "+err.Error())
		return
	}
	if req.OllamaModel != nil {
		current.ollamaModel = strings.TrimSpace(*req.OllamaModel)
	}
	if current.provider == "" {
		current.provider = "ollama"
	}
	if _, err := s.pool.Exec(r.Context(), `
		INSERT INTO user_settings (user_id, github_token_ciphertext, openai_api_key_ciphertext, openai_base_url, openai_model, ai_provider, ollama_base_url, ollama_model, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		ON CONFLICT (user_id) DO UPDATE SET
			github_token_ciphertext = EXCLUDED.github_token_ciphertext,
			openai_api_key_ciphertext = EXCLUDED.openai_api_key_ciphertext,
			openai_base_url = EXCLUDED.openai_base_url,
			openai_model = EXCLUDED.openai_model,
			ai_provider = EXCLUDED.ai_provider,
			ollama_base_url = EXCLUDED.ollama_base_url,
			ollama_model = EXCLUDED.ollama_model,
			updated_at = now()
	`, userID, nullBytes(current.githubCipher), nullBytes(current.openaiCipher), current.baseURL, current.model, current.provider, current.ollamaBase, current.ollamaModel); err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	view, err := s.view(r.Context(), userID)
	if err != nil {
		httputil.Error(w, http.StatusInternalServerError, "internal", "Internal server error")
		return
	}
	httputil.JSON(w, http.StatusOK, view)
}

func (s *Service) GitHubToken(ctx context.Context, userID string) (string, error) {
	current, err := s.load(ctx, userID)
	if err != nil {
		return "", err
	}
	return s.decrypt(current.githubCipher)
}

type AIConfig struct {
	Provider      string
	OllamaBaseURL string
	OllamaModel   string
}

func (s *Service) AI(ctx context.Context, userID string) (AIConfig, error) {
	current, err := s.load(ctx, userID)
	if err != nil {
		return AIConfig{}, err
	}
	provider := current.provider
	if provider == "" {
		provider = "ollama"
	}
	return AIConfig{Provider: provider, OllamaBaseURL: current.ollamaBase, OllamaModel: current.ollamaModel}, nil
}

func (s *Service) OpenAI(ctx context.Context, userID string) (key, baseURL, model string, err error) {
	current, err := s.load(ctx, userID)
	if err != nil {
		return "", "", "", err
	}
	key, err = s.decrypt(current.openaiCipher)
	if err != nil {
		return "", "", "", err
	}
	return key, current.baseURL, current.model, nil
}

func (s *Service) view(ctx context.Context, userID string) (View, error) {
	current, err := s.load(ctx, userID)
	if err != nil {
		return View{}, err
	}
	provider := current.provider
	if provider == "" {
		provider = "ollama"
	}
	out := View{
		OpenAIBaseURL: current.baseURL,
		OpenAIModel:   current.model,
		AIProvider:    provider,
		OllamaBaseURL: current.ollamaBase,
		OllamaModel:   current.ollamaModel,
		AIReady:       provider == "ollama" || len(current.openaiCipher) > 0,
	}
	// After ENCRYPTION_KEY is rotated the old values cannot be read. Show them as
	// not set so the user can enter them again.
	if github, err := s.decrypt(current.githubCipher); err != nil {
		slog.Warn("saved GitHub token cannot be decrypted", "user_id", userID)
	} else if github != "" {
		out.GitHubTokenSet = true
		out.GitHubTokenHint = Hint(github)
	}
	if openai, err := s.decrypt(current.openaiCipher); err != nil {
		slog.Warn("saved OpenAI key cannot be decrypted", "user_id", userID)
	} else if openai != "" {
		out.OpenAIAPIKeySet = true
		out.OpenAIAPIKeyHint = Hint(openai)
	}
	return out, nil
}

func (s *Service) load(ctx context.Context, userID string) (row, error) {
	var current row
	err := s.pool.QueryRow(ctx, `
		SELECT github_token_ciphertext, openai_api_key_ciphertext, openai_base_url, openai_model,
		       COALESCE(ai_provider, 'ollama'), COALESCE(ollama_base_url, ''), COALESCE(ollama_model, '')
		FROM user_settings WHERE user_id=$1
	`, userID).Scan(&current.githubCipher, &current.openaiCipher, &current.baseURL, &current.model, &current.provider, &current.ollamaBase, &current.ollamaModel)
	if errors.Is(err, pgx.ErrNoRows) {
		return row{}, nil
	}
	return current, err
}

func (s *Service) decrypt(ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	plain, err := crypto.Decrypt(s.encKey, ciphertext)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func Hint(secret string) string {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return ""
	}
	if len(secret) <= 4 {
		return "••••"
	}
	return "••••" + secret[len(secret)-4:]
}

func trimPtr(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func nullBytes(v []byte) any {
	if len(v) == 0 {
		return nil
	}
	return v
}
