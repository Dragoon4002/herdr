package wallet

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	hiero "github.com/hiero-ledger/hiero-sdk-go/v2/sdk"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/hedera"
)

const (
	HEDERA_MAINNET_CHAIN_ID = 295
	// Generated keys have no Hedera account until funded (HIP-583 hollow account); the row needs a PK meanwhile.
	PENDING_ACCOUNT_PREFIX = "pending:"
	SIG_RS_LEN             = 64
)

var accountPattern = regexp.MustCompile(`^0\.0\.[1-9][0-9]*$`)

var (
	ErrAccountMismatch = errors.New("wallet: account id is malformed or not controlled by this key")
	ErrNoWallet        = errors.New("wallet: not set up")
	ErrExists          = errors.New("wallet: already set up")
	ErrLocked          = errors.New("wallet: locked")
	ErrInvalidKey      = errors.New("wallet: invalid ECDSA secp256k1 private key")
)

type Info struct {
	AccountID  string `json:"account_id"`
	EVMAddress string `json:"evm_address"`
	Locked     bool   `json:"locked"`
	CreatedVia string `json:"created_via"`
}

type Accounts interface {
	Account(ctx context.Context, idOrAddress string) (hedera.Account, error)
}

type Wallet struct {
	db       *pgxpool.Pool
	accounts Accounts
	mu       sync.RWMutex
	key      *ecdsa.PrivateKey
}

func New(db *pgxpool.Pool, accounts Accounts) *Wallet { return &Wallet{db: db, accounts: accounts} }

func (w *Wallet) Import(ctx context.Context, hexKey, accountID, passphrase string) (Info, error) {
	key, err := crypto.HexToECDSA(strings.TrimPrefix(strings.TrimSpace(hexKey), "0x"))
	if err != nil {
		return Info{}, ErrInvalidKey
	}
	if accountID != "" {
		if err := w.verifyAccount(ctx, accountID, &key.PublicKey); err != nil {
			key.D.SetInt64(0)
			return Info{}, err
		}
	}
	return w.store(ctx, key, accountID, "import", passphrase)
}

// The account must exist on mainnet and be keyed (by alias or ECDSA key) to this private key.
func (w *Wallet) verifyAccount(ctx context.Context, accountID string, pub *ecdsa.PublicKey) error {
	if _, err := hiero.AccountIDFromString(accountID); err != nil || !accountPattern.MatchString(accountID) {
		return ErrAccountMismatch
	}
	acct, err := w.accounts.Account(ctx, accountID)
	if errors.Is(err, hedera.ErrNotFound) {
		return ErrAccountMismatch
	}
	if err != nil {
		return fmt.Errorf("wallet: verify account: %w", err)
	}
	byAlias := strings.EqualFold(acct.EVMAddress, crypto.PubkeyToAddress(*pub).Hex())
	byKey := strings.EqualFold(acct.Key.Key, hex.EncodeToString(crypto.CompressPubkey(pub)))
	if !byAlias && !byKey {
		return ErrAccountMismatch
	}
	return nil
}

func (w *Wallet) Generate(ctx context.Context, passphrase string) (Info, error) {
	key, err := crypto.GenerateKey()
	if err != nil {
		return Info{}, fmt.Errorf("wallet: generate: %w", err)
	}
	return w.store(ctx, key, "", "generated", passphrase)
}

func (w *Wallet) store(ctx context.Context, key *ecdsa.PrivateKey, accountID, via, passphrase string) (Info, error) {
	if len(passphrase) < MIN_PASSPHRASE {
		return Info{}, ErrWeakPassphrase
	}
	raw := crypto.FromECDSA(key)
	defer clear(raw)
	ciphertext, params, err := seal(raw, passphrase)
	if err != nil {
		return Info{}, err
	}
	if err := w.insert(ctx, crypto.PubkeyToAddress(key.PublicKey).Hex(), accountID, via, ciphertext, params); err != nil {
		return Info{}, err
	}
	w.setKey(key)
	return w.Info(ctx)
}

func (w *Wallet) insert(ctx context.Context, address, accountID, via string, ciphertext []byte, params kdfParams) error {
	if accountID == "" {
		accountID = PENDING_ACCOUNT_PREFIX + address
	}
	tag, err := w.db.Exec(ctx, `INSERT INTO exec.wallet (account_id, evm_address, key_ciphertext, kdf_params, created_via)
		SELECT $1, $2, $3, $4, $5 WHERE NOT EXISTS (SELECT 1 FROM exec.wallet)`, accountID, address, ciphertext, params, via)
	if err != nil {
		return fmt.Errorf("wallet: save: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrExists
	}
	return nil
}

func (w *Wallet) Unlock(ctx context.Context, passphrase string) error {
	var ciphertext []byte
	var params kdfParams
	err := w.db.QueryRow(ctx, `SELECT key_ciphertext, kdf_params FROM exec.wallet`).Scan(&ciphertext, &params)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoWallet
	}
	if err != nil {
		return fmt.Errorf("wallet: load: %w", err)
	}
	raw, err := open(ciphertext, params, passphrase)
	if err != nil {
		return err
	}
	defer clear(raw)
	key, err := crypto.ToECDSA(raw)
	if err != nil {
		return ErrInvalidKey
	}
	w.setKey(key)
	return nil
}

// Backup is the passphrase-sealed key exactly as stored; useless without the passphrase.
type Backup struct {
	Version       int       `json:"version"`
	EVMAddress    string    `json:"evm_address"`
	KeyCiphertext []byte    `json:"key_ciphertext"`
	KDFParams     kdfParams `json:"kdf_params"`
}

func (w *Wallet) Backup(ctx context.Context) (Backup, error) {
	b := Backup{Version: 1}
	err := w.db.QueryRow(ctx, `SELECT evm_address, key_ciphertext, kdf_params FROM exec.wallet`).Scan(&b.EVMAddress, &b.KeyCiphertext, &b.KDFParams)
	if errors.Is(err, pgx.ErrNoRows) {
		return Backup{}, ErrNoWallet
	}
	return b, err
}

func (w *Wallet) Lock() { w.setKey(nil) }

func (w *Wallet) setKey(key *ecdsa.PrivateKey) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.key != nil {
		clear(w.key.D.Bits())
		w.key.D.SetInt64(0)
	}
	w.key = key
}

func (w *Wallet) Info(ctx context.Context) (Info, error) {
	var info Info
	err := w.db.QueryRow(ctx, `SELECT account_id, evm_address, created_via FROM exec.wallet`).
		Scan(&info.AccountID, &info.EVMAddress, &info.CreatedVia)
	if errors.Is(err, pgx.ErrNoRows) {
		return Info{}, ErrNoWallet
	}
	if err != nil {
		return Info{}, fmt.Errorf("wallet: info: %w", err)
	}
	if strings.HasPrefix(info.AccountID, PENDING_ACCOUNT_PREFIX) {
		info.AccountID = ""
	}
	info.Locked = !w.Unlocked()
	return info, nil
}

func (w *Wallet) SetAccountID(ctx context.Context, accountID string) error {
	if _, err := hiero.AccountIDFromString(accountID); err != nil {
		return fmt.Errorf("wallet: account id: %w", err)
	}
	if _, err := w.db.Exec(ctx, `UPDATE exec.wallet SET account_id = $1`, accountID); err != nil {
		return fmt.Errorf("wallet: set account: %w", err)
	}
	return nil
}

func (w *Wallet) Unlocked() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.key != nil
}

func (w *Wallet) Address() (common.Address, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.key == nil {
		return common.Address{}, ErrLocked
	}
	return crypto.PubkeyToAddress(w.key.PublicKey), nil
}

func (w *Wallet) SignEVM(tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.key == nil {
		return nil, ErrLocked
	}
	return types.SignTx(tx, types.LatestSignerForChainID(chainID), w.key)
}

// The signer re-reads the key on every call, so locking the wallet also disarms any client built from it.
func (w *Wallet) HederaOperator() (hiero.PublicKey, hiero.TransactionSigner, error) {
	w.mu.RLock()
	key := w.key
	w.mu.RUnlock()
	if key == nil {
		return hiero.PublicKey{}, nil, ErrLocked
	}
	pub, err := hiero.PublicKeyFromBytesECDSA(crypto.CompressPubkey(&key.PublicKey))
	if err != nil {
		return hiero.PublicKey{}, nil, fmt.Errorf("wallet: public key: %w", err)
	}
	return pub, w.signHedera, nil
}

// Signs Hedera's way (keccak256 digest, r||s) with the in-memory key, so no SDK copy of the key is ever made.
func (w *Wallet) signHedera(message []byte) []byte {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.key == nil {
		return nil
	}
	sig, err := crypto.Sign(crypto.Keccak256(message), w.key)
	if err != nil {
		return nil
	}
	return sig[:SIG_RS_LEN]
}
