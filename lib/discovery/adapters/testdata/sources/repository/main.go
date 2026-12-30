package sample

type Order struct {
	ID string
}

func (o Order) Total() int {
	return 0
}
