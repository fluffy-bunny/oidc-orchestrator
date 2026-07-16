package downstream

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	di "github.com/fluffy-bunny/fluffy-dozm-di"
	contracts_config "github.com/fluffy-bunny/oidc-orchestrator/internal/contracts/config"
	contracts_downstream "github.com/fluffy-bunny/oidc-orchestrator/internal/contracts/downstream"
	log "github.com/rs/zerolog/log"
)

type (
	service struct {
		config            *contracts_config.Config
		discoveryDocument *contracts_downstream.DiscoveryDocument
	}
)

var _ contracts_downstream.IDownstreamOIDCService = (*service)(nil)

// New creates the downstream OIDC service by fetching the discovery document.
func New(config *contracts_config.Config) (contracts_downstream.IDownstreamOIDCService, error) {
	return newService(config)
}

// AddSingletonIDownstreamOIDCService registers the service with the DI container.
func AddSingletonIDownstreamOIDCService(builder di.ContainerBuilder) {
	di.AddSingleton[contracts_downstream.IDownstreamOIDCService](builder, newService)
}

func newService(config *contracts_config.Config) (*service, error) {
	discoveryURLStr := fmt.Sprintf("%s/.well-known/openid-configuration", config.DownStreamAuthority)

	resp, err := http.Get(discoveryURLStr) //nolint:noctx
	if err != nil {
		log.Error().Err(err).Msgf("newService: %s", discoveryURLStr)
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("discovery endpoint returned %d", resp.StatusCode)
		log.Error().Err(err).Msgf("newService: %s", discoveryURLStr)
		return nil, err
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error().Err(err).Msgf("newService read body: %s", discoveryURLStr)
		return nil, err
	}
	log.Info().Msgf("newService: %s", body)

	discoveryDocument := &contracts_downstream.DiscoveryDocument{}
	if err = json.Unmarshal(body, discoveryDocument); err != nil {
		log.Error().Err(err).Msgf("newService unmarshal: %s", discoveryURLStr)
		return nil, err
	}
	return &service{
		config:            config,
		discoveryDocument: discoveryDocument,
	}, nil
}

func (s *service) GetDiscoveryDocument() (*contracts_downstream.DiscoveryDocument, error) {
	copy := &contracts_downstream.DiscoveryDocument{}
	*copy = *s.discoveryDocument
	return copy, nil
}

func (s *service) GetJWKS() (interface{}, error) {
	jwksURL := s.discoveryDocument.JwksURI
	resp, err := http.Get(jwksURL) //nolint:noctx
	if err != nil {
		log.Error().Err(err).Msgf("GetJWKS: %s", jwksURL)
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("jwks endpoint returned %d", resp.StatusCode)
		log.Error().Err(err).Msgf("GetJWKS: %s", jwksURL)
		return nil, err
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Error().Err(err).Msgf("GetJWKS read body: %s", jwksURL)
		return nil, err
	}
	log.Info().Msgf("GetJWKS: %s", body)
	var jwks interface{}
	if err = json.Unmarshal(body, &jwks); err != nil {
		log.Error().Err(err).Msgf("GetJWKS unmarshal: %s", jwksURL)
		return nil, err
	}
	return jwks, nil
}

// doFormPost sends a POST with application/x-www-form-urlencoded body and returns the response bytes.
func doFormPost(ctx context.Context, endpoint, authHeader string, form url.Values) ([]byte, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", authHeader)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "Go-http-client/1.1")

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status code: %d", resp.StatusCode)
	}
	return body, nil
}

func (s *service) RefreshToken(ctx context.Context, authToken string, request *contracts_downstream.RefreshTokenRequest) (*contracts_downstream.RefreshTokenResponse, error) {
	form := url.Values{
		"grant_type":    {request.RefreshToken},
		"refresh_token": {request.RefreshToken},
	}
	if request.Scope != "" {
		form.Set("scope", request.Scope)
	}
	form.Set("grant_type", "refresh_token")

	body, err := doFormPost(ctx, s.discoveryDocument.TokenEndpoint, authToken, form)
	if err != nil {
		log.Error().Err(err).Msgf("RefreshToken: %s", s.discoveryDocument.TokenEndpoint)
		return nil, err
	}
	log.Info().Msgf("RefreshToken: %s", body)
	response := &contracts_downstream.RefreshTokenResponse{}
	if err = json.Unmarshal(body, response); err != nil {
		log.Error().Err(err).Msgf("RefreshToken unmarshal: %s", s.discoveryDocument.TokenEndpoint)
		return nil, err
	}
	return response, nil
}

func (s *service) ExchangeCodeForToken(ctx context.Context, authToken string, code string, redirectURL string) (*contracts_downstream.AuthorizationCodeResponse, error) {
	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURL},
	}
	body, err := doFormPost(ctx, s.discoveryDocument.TokenEndpoint, authToken, form)
	if err != nil {
		log.Error().Err(err).Msgf("ExchangeCodeForToken: %s", s.discoveryDocument.TokenEndpoint)
		return nil, err
	}
	log.Info().Msgf("ExchangeCodeForToken: %s", body)
	response := &contracts_downstream.AuthorizationCodeResponse{}
	if err = json.Unmarshal(body, response); err != nil {
		log.Error().Err(err).Msgf("ExchangeCodeForToken unmarshal: %s", s.discoveryDocument.TokenEndpoint)
		return nil, err
	}
	return response, nil
}
