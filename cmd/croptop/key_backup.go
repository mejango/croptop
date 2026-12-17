package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"filippo.io/age"
	"github.com/mejango/croptop/internal/store"
	"golang.org/x/term"
)

func backupPassphrase(prompt string) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, errors.New("enter the backup passphrase at an interactive terminal")
	}
	fmt.Fprint(os.Stderr, prompt)
	pass, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, err
	}
	if len(pass) == 0 {
		return nil, errors.New("the backup passphrase cannot be empty")
	}
	return pass, nil
}

func (a *app) keyBackup(site *store.Site, path string, restore bool) error {
	pass, err := backupPassphrase("Backup passphrase: ")
	if err != nil {
		return err
	}
	defer clear(pass)
	if !restore {
		again, err := backupPassphrase("Repeat passphrase: ")
		if err != nil {
			return err
		}
		defer clear(again)
		if !bytes.Equal(pass, again) {
			return errors.New("passphrases do not match")
		}
	}
	return a.keyBackupWithPassphrase(site, path, restore, string(pass))
}

// Match age's scrypt default and bound the cost specified by an input file.
const backupWorkFactor = 18

func readKeyFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const maxBackup = 64 << 10
	data, err := io.ReadAll(io.LimitReader(file, maxBackup+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBackup {
		return nil, errors.New("site key backup is too large")
	}

	return data, nil
}

func decryptBackup(data []byte, pass string) ([]byte, error) {
	identity, err := age.NewScryptIdentity(pass)
	if err != nil {
		return nil, err
	}
	identity.SetMaxWorkFactor(backupWorkFactor)
	reader, err := age.Decrypt(bytes.NewReader(data), identity)
	if err != nil {
		return nil, err
	}
	// Authenticate the entire payload before changing local keys.
	return io.ReadAll(reader)
}

func (a *app) keyBackupWithPassphrase(site *store.Site, path string, restore bool, pass string) error {
	ks := a.keystore()
	publicDir := a.store.PublicDir(site.ID)
	if restore {
		data, err := readKeyFile(path)
		if err != nil {
			return err
		}
		pem, err := decryptBackup(data, pass)
		defer clear(pem)
		if err != nil {
			return err
		}
		return ks.RestoreSite(site, publicDir, pem)
	}

	recipient, err := age.NewScryptRecipient(pass)
	if err != nil {
		return err
	}
	recipient.SetWorkFactor(backupWorkFactor)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			out.Close()
			os.Remove(path)
		}
	}()
	if _, err := ks.EnsureSite(site, publicDir); err != nil {
		return err
	}
	pem, err := ks.ExportPEM(site.ID)
	if err != nil {
		return err
	}
	defer clear(pem)
	writer, err := age.Encrypt(out, recipient)
	if err != nil {
		return err
	}
	if _, err := writer.Write(pem); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	complete = true
	return nil
}

// Keep the decrypted backup in memory when adopting on a new machine.
func adoptionKey(path string, prompt func(string) ([]byte, error)) ([]byte, error) {
	data, err := readKeyFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte("age-encryption.org/v1\n")) {
		return data, err
	}
	pass, err := prompt("Backup passphrase: ")
	if err != nil {
		return nil, err
	}
	defer clear(pass)
	return decryptBackup(data, string(pass))
}
