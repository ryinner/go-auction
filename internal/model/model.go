package model

type User struct {
	ID           int
	Email        string
	PasswordHash string
}

type Lot struct {
	ID           int
	Title        string
	StartPrice   int
	CurrentPrice int
	Step         int
	Owner        User
	Leader       User
}
