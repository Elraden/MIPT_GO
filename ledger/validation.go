package ledger

func CheckValid(v Validatable) error {
	return v.Validate()
}
