/*
Copyright AppsCode Inc. and Contributors

Licensed under the AppsCode Community License 1.0.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    https://github.com/appscode/licenses/raw/1.0.0/AppsCode-Community-1.0.0.md

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package aws_kms

import (
	"context"
	"fmt"

	"kubevault.dev/unsealer/pkg/kv"
	"kubevault.dev/unsealer/pkg/kv/util"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
)

type awsKMS struct {
	store      kv.Service
	kmsService *kms.Client

	kmsID string
}

var _ kv.Service = &awsKMS{}

func NewWithConfig(cfg aws.Config, store kv.Service, kmsID string) (kv.Service, error) {
	if kmsID == "" {
		return nil, fmt.Errorf("invalid kmsID specified: '%s'", kmsID)
	}

	if region := util.GetAWSRegion(); region != "" {
		cfg.Region = region
	}

	return &awsKMS{
		store:      store,
		kmsService: kms.NewFromConfig(cfg),
		kmsID:      kmsID,
	}, nil
}

func New(store kv.Service, kmsID string) (kv.Service, error) {
	cfg, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		return nil, err
	}

	return NewWithConfig(cfg, store, kmsID)
}

func (a *awsKMS) decrypt(cipherText []byte) ([]byte, error) {
	out, err := a.kmsService.Decrypt(context.TODO(), &kms.DecryptInput{
		CiphertextBlob: cipherText,
		EncryptionContext: map[string]string{
			"Tool": "vault-unsealer",
		},
		GrantTokens: []string{},
	})
	if err != nil {
		return nil, err
	}
	return out.Plaintext, nil
}

func (a *awsKMS) Get(key string) ([]byte, error) {
	cipherText, err := a.store.Get(key)
	if err != nil {
		return nil, err
	}

	return a.decrypt(cipherText)
}

func (a *awsKMS) encrypt(plainText []byte) ([]byte, error) {
	out, err := a.kmsService.Encrypt(context.TODO(), &kms.EncryptInput{
		KeyId:     aws.String(a.kmsID),
		Plaintext: plainText,
		EncryptionContext: map[string]string{
			"Tool": "vault-unsealer",
		},
		GrantTokens: []string{},
	})
	if err != nil {
		return nil, err
	}
	return out.CiphertextBlob, nil
}

func (a *awsKMS) Set(key string, val []byte) error {
	cipherText, err := a.encrypt(val)
	if err != nil {
		return err
	}

	return a.store.Set(key, cipherText)
}

func (a *awsKMS) CheckWriteAccess() error {
	return a.store.CheckWriteAccess()
}

func (g *awsKMS) Test(key string) error {
	inputString := "test"

	err := g.store.Test(key)
	if err != nil {
		return fmt.Errorf("test of backend store failed: %s", err.Error())
	}

	cipherText, err := g.encrypt([]byte(inputString))
	if err != nil {
		return err
	}

	plainText, err := g.decrypt(cipherText)
	if err != nil {
		return err
	}

	if string(plainText) != inputString {
		return fmt.Errorf("encryped and decryped text doesn't match: exp: '%v', act: '%v'", inputString, string(plainText))
	}

	return nil
}
