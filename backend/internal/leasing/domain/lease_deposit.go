package domain

type Deposit struct {
	Amount  int
	DueDate Date
}

// LeaseDeposit returns the lease deposit and whether to create a charge.
func LeaseDeposit(start Date, amount int) (Deposit, bool) {
	return Deposit{Amount: amount, DueDate: start}, amount > 0
}
