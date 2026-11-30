//go:build !darwin

package keychain

func quiet(Item) (string, error) { return "", ErrUnsupported }

func prompting(Item) (string, error) { return "", ErrUnsupported }
