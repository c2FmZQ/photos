//
// Copyright 2021-2022 TTBT Enterprises LLC
//
// This file is part of c2FmZQ (https://c2FmZQ.org/).
//
// c2FmZQ is free software: you can redistribute it and/or modify it under the
// terms of the GNU General Public License as published by the Free Software
// Foundation, either version 3 of the License, or (at your option) any later
// version.
//
// c2FmZQ is distributed in the hope that it will be useful, but WITHOUT ANY
// WARRANTY; without even the implied warranty of MERCHANTABILITY or FITNESS FOR
// A PARTICULAR PURPOSE. See the GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License along with
// c2FmZQ. If not, see <https://www.gnu.org/licenses/>.

package stingle

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"reflect"
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	senderKey := MakeSecretKeyForTest()
	receiverKey := MakeSecretKeyForTest()

	msg := []byte("blah blah blah 123")
	encrypted, err := EncryptMessage(msg, receiverKey.PublicKey(), senderKey)
	if err != nil {
		t.Fatalf("EncryptMessage failed, err: %v", err)
	}

	if got, err := DecryptMessage(encrypted, senderKey.PublicKey(), receiverKey); err != nil {
		t.Errorf("DecryptMessage failed, err: %v", err)
	} else if !bytes.Equal(got, msg) {
		t.Errorf("DecryptMessage got %q, want %q", got, msg)
	}
}

func TestSealBox(t *testing.T) {
	key := MakeSecretKeyForTest()
	msg := []byte("foo bar")
	enc, err := key.PublicKey().SealBox(msg)
	if err != nil {
		t.Fatalf("SealBox failed: %v", err)
	}

	dec, err := key.SealBoxOpen(enc)
	if err != nil {
		t.Fatalf("SealBoxOpen failed: %v", err)
	}
	if want, got := msg, dec; !reflect.DeepEqual(want, got) {
		t.Errorf("SealBoxOpen returned unexpected result: Want %q, got %q", want, got)
	}
}

func TestSymmetric(t *testing.T) {
	nonce := []byte("abcdefghijklmnopqrstuvwx")
	key := []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ123456")
	msg := []byte("Hello world!")

	enc := EncryptSymmetric(msg, nonce, key)
	dec, err := DecryptSymmetric(enc, nonce, key)
	if err != nil {
		t.Fatalf("DecryptSymmetric: %v", err)
	}
	if want, got := msg, dec; !bytes.Equal(want, got) {
		t.Errorf("DecryptSymmetric: want %q, got %q", want, got)
	}
}

func TestSecurityTruncatedStreamAndMalformedHeader(t *testing.T) {
	hdr := &Header{
		FileID:       []byte("01234567890123456789012345678901"),
		Version:      1,
		ChunkSize:    64,
		DataSize:     100,
		SymmetricKey: []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ123456"),
		FileType:     FileTypePhoto,
		Filename:     []byte("test.jpg"),
	}
	defer hdr.Wipe()

	// Empty ciphertext stream when DataSize > 0 must return io.ErrUnexpectedEOF (SEC-16).
	sr := DecryptFile(bytes.NewReader(nil), hdr)
	if _, err := io.ReadAll(sr); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("Expected io.ErrUnexpectedEOF on truncated stream, got %v", err)
	}

	// Sub-overhead chunk must not panic and must return io.ErrUnexpectedEOF (SEC-11).
	srShort := DecryptFile(bytes.NewReader([]byte{0, 0, 0, 5, 1, 2, 3, 4, 5}), hdr)
	if _, err := io.ReadAll(srShort); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("Expected io.ErrUnexpectedEOF on short chunk, got %v", err)
	}

	// Malformed short sealed payload in DecryptHeader must return error without panicking (SEC-11).
	sk := MakeSecretKeyForTest()
	defer sk.Wipe()
	shortPayload, err := sk.PublicKey().SealBox([]byte("short"))
	if err != nil {
		t.Fatalf("SealBox failed: %v", err)
	}
	var buf bytes.Buffer
	buf.Write([]byte{'S', 'P', 1})
	buf.Write(make([]byte, 32))
	buf.Write([]byte{0, 0, 0, byte(len(shortPayload))})
	buf.Write(shortPayload)
	if _, err := DecryptHeader(&buf, sk); err == nil {
		t.Errorf("Expected error on malformed short header, got nil")
	}

	// Album.SK must reject mismatched public/private keys (SEC-22).
	albumSK := MakeSecretKeyForTest()
	defer albumSK.Wipe()
	otherSK := MakeSecretKeyForTest()
	defer otherSK.Wipe()
	encPK, err := sk.PublicKey().SealBoxBase64(albumSK.ToBytes())
	if err != nil {
		t.Fatalf("SealBoxBase64 failed: %v", err)
	}
	album := Album{
		PublicKey:     base64.StdEncoding.EncodeToString(otherSK.PublicKey().ToBytes()),
		EncPrivateKey: encPK,
	}
	if _, err := album.SK(sk); err == nil {
		t.Errorf("Expected Album.SK to fail on mismatched PublicKey")
	}
}

func TestLowOrderPublicKeysRejected(t *testing.T) {
	lowOrderPoints := [][]byte{
		make([]byte, 32), // all zeros (order 1)
		{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		{0xe0, 0xeb, 0x7a, 0x7c, 0x3b, 0x41, 0xb8, 0xae, 0x16, 0x56, 0xe3, 0xfa, 0xf1, 0x9f, 0xc4, 0x6a, 0xda, 0x09, 0x8d, 0xeb, 0x9c, 0x32, 0xb1, 0xfd, 0x86, 0x62, 0x05, 0x16, 0x5f, 0x49, 0xb8, 0x00},
		{0x5f, 0x9c, 0x95, 0xbc, 0xa3, 0x50, 0x8c, 0x24, 0xb1, 0xd0, 0xb1, 0x55, 0x9c, 0x83, 0xef, 0x5b, 0x04, 0x44, 0x5c, 0xc4, 0x58, 0x1c, 0x8e, 0x86, 0xd8, 0x22, 0x4e, 0xdd, 0xd0, 0x9f, 0x11, 0x57},
		{0xec, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
		{0xed, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
		{0xee, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
	}

	sk := MakeSecretKeyForTest()
	defer sk.Wipe()

	for i, raw := range lowOrderPoints {
		if _, err := ParsePublicKey(raw); err == nil {
			t.Errorf("case %d: ParsePublicKey accepted low-order point", i)
		}
		pk := PublicKeyFromBytes(raw)
		if err := pk.Validate(); err == nil {
			t.Errorf("case %d: Validate accepted low-order point", i)
		}
		if _, err := pk.SealBox([]byte("hello")); err == nil {
			t.Errorf("case %d: SealBox accepted low-order point", i)
		}
		if _, err := pk.SealBoxBase64([]byte("hello")); err == nil {
			t.Errorf("case %d: SealBoxBase64 accepted low-order point", i)
		}
		if _, err := EncryptMessage([]byte("hello"), pk, sk); err == nil {
			t.Errorf("case %d: EncryptMessage accepted low-order point", i)
		}
		if _, err := EncryptAlbumMetadata(AlbumMetadata{Name: "test"}, pk); err == nil {
			t.Errorf("case %d: EncryptAlbumMetadata accepted low-order point", i)
		}
		c := Contact{PublicKey: base64.StdEncoding.EncodeToString(raw)}
		if _, err := c.PK(); err == nil {
			t.Errorf("case %d: Contact.PK accepted low-order point", i)
		}
		bundle := MakeKeyBundle(pk)
		if _, _, err := DecodeKeyBundle(bundle); err == nil {
			t.Errorf("case %d: DecodeKeyBundle accepted low-order point", i)
		}
	}
}
