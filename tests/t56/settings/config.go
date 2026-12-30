package settings

type Config struct {
	Database    string `env:"ORDERS_DB" validate:"required"`
	BuyerToken  string `env:"ORDERS_BUYER" validate:"required"`
	ReaderToken string `env:"ORDERS_READER" validate:"required"`
}
