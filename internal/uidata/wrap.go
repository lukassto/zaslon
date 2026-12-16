package uidata

import "fmt"

// wrap marks an error of the database layer as ours.
func wrap(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("uidata: %w", err)
}
