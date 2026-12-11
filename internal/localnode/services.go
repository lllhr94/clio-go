package localnode

import (
	"crypto/rand"
	"errors"
	"slices"
	"strings"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/agent/pi"
	"github.com/lllhr94/clio-go/internal/credentials"
)

const Compatible = pi.Compatible

type ModelService struct {
	ID, Provider, Address, Model string
	Keyless, Invalid             bool
}

type vault interface {
	open(string) credentials.Store
	list() ([]string, error)
	remove(string) error
}

type systemVault struct{ dir, nodeID string }

func (v systemVault) open(id string) credentials.Store {
	return credentials.Open(v.dir, v.nodeID, id)
}
func (v systemVault) list() ([]string, error) { return credentials.ListInstances(v.nodeID) }
func (v systemVault) remove(id string) error  { return credentials.DeleteInstance(v.nodeID, id) }

func Providers() []string {
	list := pi.Providers()
	slices.Sort(list)
	return list
}

func Models(provider string) []string { return pi.Models(provider) }

func (n *Node) Services() ([]ModelService, error) {
	ids, err := n.keys.list()
	if err != nil {
		return nil, err
	}
	slices.Sort(ids)
	var services []ModelService
	for _, id := range ids {
		r, err := credentials.LoadModelKey(n.keys.open(id), id)
		if errors.Is(err, credentials.ErrMissing) {
			continue
		}
		if errors.Is(err, credentials.ErrInvalidRecord) {
			services = append(services, ModelService{ID: id, Invalid: true})
			continue
		}
		if err != nil {
			return nil, err
		}
		clear(r.Key)
		address := r.BaseURL
		if address == "" {
			address = r.Origin
		}
		model := r.Model
		if models := Models(r.Provider); model == "" && len(models) != 0 {
			model = models[0]
		}
		services = append(services, ModelService{ID: id, Provider: r.Provider, Address: address, Model: model, Keyless: r.Keyless})
	}
	return services, nil
}

var (
	errKeyless = errors.New("只有 OpenAI 兼容服务可以选择无需密钥。")
	errModelID = errors.New("请输入模型服务提供的模型 ID。")
)

// AddService saves both the binding and the key in one vault operation.
// The node consumes key and returns only the new entry's opaque identifier.
func (n *Node) AddService(provider, address, model string, keyless bool, key []byte) (string, error) {
	defer clear(key)
	record, err := pi.Configure(provider, strings.TrimSpace(address))
	if err != nil {
		if errors.Is(err, agent.ErrUnknownService) {
			return "", errors.New("请选择支持的模型服务类型。")
		}
		return "", err
	}
	if keyless && provider != Compatible {
		return "", errKeyless
	}
	model = strings.TrimSpace(model)
	if model == "" || (provider != Compatible && !slices.Contains(Models(provider), model)) {
		return "", errModelID
	}
	record.Model, record.Keyless = model, keyless
	if !keyless {
		record.Key = key
	}
	id := "service-" + rand.Text()
	id = strings.ToLower(id)
	if err := record.Save(n.keys.open(id)); err != nil {
		return "", err
	}
	return id, nil
}

func (n *Node) RemoveService(id string) error {
	if !credentials.ValidInstance(id) {
		return credentials.ErrInvalidRecord
	}
	return n.keys.remove(id)
}
