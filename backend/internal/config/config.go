package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config centraliza as variáveis de ambiente do backend.
type Config struct {
	Port                    string
	DatabaseURL             string
	JWTSecret               string
	DirectorAddress         string
	DirectorPrivateKey      string
	RPCURL                  string
	EduTokenAddress         string
	EducaChainAddress       string
	IdentityRegistryAddress string
	ChainID                 int64
	RelayGasLimit           uint64
	CycleInterval           time.Duration
	CycleTopN               int
	CycleRewardPerWinner    string
	CycleResetXP            bool
	RateLimitAuth           int
	RateLimitAPI            int
	SeedDemoUsers           bool
	SeedDirectorEmail       string
	SeedDirectorPassword    string
	SeedTeacherEmail        string
	SeedTeacherPassword     string
	SeedStudentEmail        string
	SeedStudentPassword     string
}

// Validate valida a configuração obrigatória para o servidor subir.
func (c *Config) Validate() error {
	if c.JWTSecret == "" {
		return errors.New("JWT_SECRET e obrigatorio")
	}
	if c.DirectorPrivateKey == "" {
		return errors.New("DIRECTOR_PRIVATE_KEY e obrigatorio (chave da Diretoria/relayer)")
	}
	if c.RPCURL == "" {
		return errors.New("RPC_URL e obrigatorio")
	}
	if c.EducaChainAddress == "" {
		return errors.New("EDUCACHAIN_ADDRESS e obrigatorio")
	}
	return nil
}

// Load lê as variáveis de ambiente com defaults para desenvolvimento local.
func Load() (*Config, error) {
	chainID := int64(1)
	if v := os.Getenv("CHAIN_ID"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("CHAIN_ID invalido: %w", err)
		}
		chainID = n
	}

	// Default 2.5M: cobre o deploy do ONCHAINID (~1.19M) e demais transações da
	// Diretoria (grantEdu, addClaim, registerIdentity, pause). Definir 0 deixa o
	// relayer estimar o gás via RPC (uso local/dev).
	gasLimit := uint64(2_500_000)
	if v := os.Getenv("RELAY_GAS_LIMIT"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("RELAY_GAS_LIMIT invalido: %w", err)
		}
		gasLimit = n
	}

	// Regra do Top 5: cron de fechamento de ciclo. 0 desliga o cron automático
	// (o fechamento continua disponível via POST /api/cycle/close).
	cycleInterval := time.Duration(0)
	if v := os.Getenv("CYCLE_INTERVAL"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("CYCLE_INTERVAL invalido (segundos): %w", err)
		}
		cycleInterval = time.Duration(n) * time.Second
	}
	cycleTopN := 5
	if v := os.Getenv("CYCLE_TOP_N"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("CYCLE_TOP_N invalido: %w", err)
		}
		cycleTopN = n
	}
	cycleResetXP := true
	if v := os.Getenv("CYCLE_RESET_XP"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("CYCLE_RESET_XP invalido: %w", err)
		}
		cycleResetXP = b
	}
	seedDemoUsers := true
	if v := os.Getenv("SEED_DEMO_USERS"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("SEED_DEMO_USERS invalido: %w", err)
		}
		seedDemoUsers = b
	}

	// Rate limit por IP (requisições por minuto). Auth é mais restrito para
	// mitigar força bruta em login/registro/nonce.
	rateLimitAuth := 10
	if v := os.Getenv("RATE_LIMIT_AUTH"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("RATE_LIMIT_AUTH invalido: %w", err)
		}
		rateLimitAuth = n
	}
	rateLimitAPI := 120
	if v := os.Getenv("RATE_LIMIT_API"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("RATE_LIMIT_API invalido: %w", err)
		}
		rateLimitAPI = n
	}

	return &Config{
		Port:                    getEnv("PORT", "3000"),
		DatabaseURL:             getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/educachain?sslmode=disable"),
		JWTSecret:               os.Getenv("JWT_SECRET"),
		DirectorAddress:         os.Getenv("DIRECTOR_ADDRESS"),
		DirectorPrivateKey:      os.Getenv("DIRECTOR_PRIVATE_KEY"),
		RPCURL:                  getEnv("RPC_URL", "http://127.0.0.1:8545"),
		EduTokenAddress:         os.Getenv("EDU_TOKEN_ADDRESS"),
		EducaChainAddress:       os.Getenv("EDUCACHAIN_ADDRESS"),
		IdentityRegistryAddress: os.Getenv("IDENTITY_REGISTRY_ADDRESS"),
		ChainID:                 chainID,
		RelayGasLimit:           gasLimit,
		CycleInterval:           cycleInterval,
		CycleTopN:               cycleTopN,
		CycleRewardPerWinner:    getEnv("CYCLE_REWARD_PER_WINNER", "50"),
		CycleResetXP:            cycleResetXP,
		RateLimitAuth:           rateLimitAuth,
		RateLimitAPI:            rateLimitAPI,
		SeedDemoUsers:           seedDemoUsers,
		SeedDirectorEmail:       getEnv("SEED_DIRECTOR_EMAIL", "diretor@educa.local"),
		SeedDirectorPassword:    getEnv("SEED_DIRECTOR_PASSWORD", "senha-diretor-1"),
		SeedTeacherEmail:        getEnv("SEED_TEACHER_EMAIL", "professor@educa.local"),
		SeedTeacherPassword:     getEnv("SEED_TEACHER_PASSWORD", "senha-professor-1"),
		SeedStudentEmail:        getEnv("SEED_STUDENT_EMAIL", "aluno@educa.local"),
		SeedStudentPassword:     getEnv("SEED_STUDENT_PASSWORD", "senha-aluno-1"),
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
