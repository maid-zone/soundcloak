package instances

import (
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"sync/atomic"
	"time"

	"git.maid.zone/stuff/soundcloak/lib/cfg"
	"git.maid.zone/stuff/soundcloak/lib/sc"
	"github.com/valyala/fasthttp"
)

// https://git.maid.zone/laptop/some-utils/src/branch/main/netstuff/init.go
// https://git.maid.zone/stuff/soundcloak-instances/src/branch/v2/data/init.go

type HostInfo struct {
	IP           string
	Organisation string
	ASN          string
	Country      string
	Anycast      bool
}

type InstanceStatus struct {
	Error          string
	SkippedResolve bool
}

// JSON list doesnt have DefaultPreferences and GetWebProfiles
type InstanceInfo struct {
	DefaultPreferences cfg.Preferences
	Commit             string
	Repo               string
	ProxyImages        bool
	ProxyStreams       bool
	Restream           bool
	GetWebProfiles     bool
	EnableAPI          bool
}

type JSONInstance struct {
	URL   string
	Onion string
	I2P   string
	I2PA  string
	I2PAH string
	Ygg   string
	YggD  string
	YggA  string

	Settings InstanceInfo
	Status   InstanceStatus
	Host     HostInfo

	URLHost string `json:"-"`
}

var list atomic.Pointer[[]JSONInstance]

func fetch() error {
	httpc := &fasthttp.Client{DialDualStack: cfg.DialDualStack}
	req := fasthttp.AcquireRequest()
	req.SetRequestURI(cfg.FetchInstancesFrom)
	req.Header.SetUserAgent("Mozilla/5.0 (soundcloak)")
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd")

	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseRequest(req)
	defer fasthttp.ReleaseResponse(resp)

	err := sc.DoWithRetryAll(httpc, req, resp)
	if err != nil {
		return err
	}

	data, err := resp.BodyUncompressed()
	if err != nil {
		data = resp.Body()
	}

	var l []JSONInstance
	err = json.Unmarshal(data, &l)
	if err != nil {
		return err
	}

	uri := req.URI()
	uri.Reset()
	l2 := make([]JSONInstance, 0, len(l))
	for _, instance := range l {
		if uri.Parse(nil, cfg.S2b(instance.URL)) != nil {
			continue
		}
		instance.URLHost = string(uri.Host())
		if slices.Contains(cfg.IgnoreInstances, instance.URLHost) || slices.Contains(cfg.RecommendedInstances, instance.URLHost) {
			continue
		}
		l2 = append(l2, instance)
	}
	list.Store(&l2)
	return nil
}
func init() {
	if cfg.FetchInstances {
		uri := fasthttp.AcquireURI()
		err := uri.Parse(nil, cfg.S2b(cfg.FetchInstancesFrom))
		if err != nil || len(cfg.FetchInstancesFrom) == 0 || len(uri.Host()) == 0 {
			log.Fatalf("FetchInstancesFrom: %q is not a valid URL\n", cfg.FetchInstancesFrom)
		}
		fasthttp.ReleaseURI(uri)

		err = fetch()
		if err != nil {
			log.Printf("failed to fetch instance list: %v\n", err)
		}
		go func() {
			ticker := time.NewTicker(cfg.InstancesTTL)
			for range ticker.C {
				err := fetch()
				if err != nil {
					fmt.Printf("failed to fetch instance list: %v, using stale list\n", err)
				}
			}
		}()
	}
}

func List() []JSONInstance {
	i := list.Load()
	if i == nil {
		return nil
	}
	return *i
}
