package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/hcs"
)

const (
	PRICES_TOPIC   = "prices"
	PRICES_MEMO    = "herdr prices v1"
	DEFAULT_MODEL  = "qwen/qwen3.8-27b"
	PROFILE_TYPE   = 1
	PROFILE_SCHEMA = "1.0"
)

var Committee = []string{"analysts", "bull", "bear", "trader", "risk", "pm"}

type Profile struct {
	Version     string            `json:"version"`
	Type        int               `json:"type"`
	DisplayName string            `json:"display_name"`
	UAID        string            `json:"uaid"`
	Properties  ProfileProperties `json:"properties"`
}

type ProfileProperties struct {
	Fund           string   `json:"fund,omitempty"`
	DecisionsTopic string   `json:"decisionsTopic"`
	PricesTopic    string   `json:"pricesTopic,omitempty"`
	Model          string   `json:"model"`
	Committee      []string `json:"committee"`
}

// Service mutex serialises creation so two callers never pay for duplicate topics.
type Service struct {
	DB    *pgxpool.Pool
	HCS   *hcs.Client
	Model string
	mu    sync.Mutex
}

// Funds are often already named "Herdr ...", so the brand prefix is only added when missing.
func DisplayName(fundName string) string {
	if strings.HasPrefix(strings.ToLower(fundName), "herdr") {
		return fundName + " AI"
	}
	return "Herdr " + fundName + " AI"
}

// Ensure is idempotent per fund name: a stored identity is returned without touching the network.
func (s *Service) Ensure(ctx context.Context, fundName string) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if uaid, topic, ok, err := s.stored(ctx, fundName); ok || err != nil {
		return uaid, topic, err
	}
	return s.create(ctx, fundName)
}

func (s *Service) create(ctx context.Context, fundName string) (string, string, error) {
	uaid := UAID(Params{Name: DisplayName(fundName), Version: AGENT_VERSION, Protocol: PROTOCOL,
		NativeID: NativeID(s.HCS.Account()), Registry: REGISTRY, Skills: DefaultSkills})
	decisions, err := s.HCS.CreateTopic(uaid)
	if err != nil {
		return "", "", err
	}
	profileTopic, err := s.publishProfile(ctx, fundName, uaid, decisions)
	if err != nil {
		return "", "", err
	}
	if err := s.HCS.SetAccountMemo("hcs-11:hcs://1/" + profileTopic); err != nil {
		slog.Warn("identity: account memo not set", "err", err)
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO shared.hcs_identities (fund_name, uaid, decisions_topic, profile_topic)
		VALUES ($1, $2, $3, $4)`, fundName, uaid, decisions, profileTopic)
	return uaid, decisions, wrap("identity: store", err)
}

func wrap(msg string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", msg, err)
}

func (s *Service) publishProfile(ctx context.Context, fundName, uaid, decisions string) (string, error) {
	prices, _, err := s.topic(ctx, PRICES_TOPIC)
	if err != nil {
		return "", err
	}
	topic, err := s.HCS.CreateTopic("hcs-11 profile " + uaid)
	if err != nil {
		return "", err
	}
	profile := Profile{Version: PROFILE_SCHEMA, Type: PROFILE_TYPE, DisplayName: DisplayName(fundName), UAID: uaid,
		Properties: ProfileProperties{DecisionsTopic: decisions, PricesTopic: prices, Model: orDefault(s.Model, DEFAULT_MODEL), Committee: Committee}}
	return topic, s.HCS.Publish(ctx, topic, profile)
}

func (s *Service) EnsurePricesTopic(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok, err := s.topic(ctx, PRICES_TOPIC); ok || err != nil {
		return id, err
	}
	id, err := s.HCS.CreateTopic(PRICES_MEMO)
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO shared.hcs_topics (name, topic_id) VALUES ($1, $2)`, PRICES_TOPIC, id)
	if err != nil {
		return "", fmt.Errorf("identity: store topic: %w", err)
	}
	return id, nil
}

// PricesTopic reads the stored topic without creating one; "" means not created yet.
func (s *Service) PricesTopic(ctx context.Context) (string, error) {
	id, _, err := s.topic(ctx, PRICES_TOPIC)
	return id, err
}

func (s *Service) stored(ctx context.Context, fundName string) (string, string, bool, error) {
	var uaid, topic string
	err := s.DB.QueryRow(ctx, `SELECT uaid, decisions_topic FROM shared.hcs_identities WHERE fund_name = $1`, fundName).Scan(&uaid, &topic)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("identity: load: %w", err)
	}
	return uaid, topic, true, nil
}

func (s *Service) topic(ctx context.Context, name string) (string, bool, error) {
	var id string
	err := s.DB.QueryRow(ctx, `SELECT topic_id FROM shared.hcs_topics WHERE name = $1`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("identity: load topic: %w", err)
	}
	return id, true, nil
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
