package b2bcatalog

import (
	"errors"

	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
)

// B2B 目录/询盘 Solution Pack 与纺织子 Pack 的显式标识。
const (
	PackKey            = "b2b-catalog"
	PackVersion        = "1.0.0"
	TextilePackKey     = "textile-fabric"
	TextilePackVersion = "1.0.0"
)

// Manifest 返回通用 B2B 目录/询盘 Solution Pack 的显式 Manifest。
// 它只声明能力契约，不包含 Jianye 的品牌、内容、产品记录、声明或凭证。
func Manifest() manifest.Manifest {
	return manifest.Manifest{
		Key: PackKey, Version: PackVersion, Kind: manifest.KindSolution, Owner: "iotames", License: "Apache-2.0",
		Description: "Reusable B2B product catalog and inquiry pack: catalog search/compare and manual sales follow-up without orders or payment.",
		Compatibility: manifest.Compatibility{
			ExperienceKinds: []string{"catalog", "marketplace"},
			Channels:        []string{"web"},
			SiteCreatorAPI:  ">=1.0.0 <2.0.0",
			Runtime:         ">=1.0.0 <2.0.0",
		},
		Provides: manifest.Content{
			Services:         []string{"catalog", "inquiry"},
			Tools:            []string{"catalog.search", "catalog.compare", "inquiry.submit"},
			Events:           []string{"inquiry.submitted", "followup.task.created"},
			Schemas:          []string{"catalog.product", "catalog.inquiry"},
			Components:       []string{"catalog.product-grid", "catalog.product-detail", "inquiry.form"},
			Permissions:      []string{"catalog.public.read", "inquiry.public.submit"},
			AcceptanceSuites: []string{"catalog-inquiry-b2b"},
		},
	}
}

// TextileManifest 返回纺织（面料）扩展 Capability Pack 的 Manifest；它依赖通用 B2B 目录/询盘 Pack。
func TextileManifest() manifest.Manifest {
	return manifest.Manifest{
		Key: TextilePackKey, Version: TextilePackVersion, Kind: manifest.KindCapability, Owner: "iotames", License: "Apache-2.0",
		Description: "Textile/fabric extension: fiber composition, construction, measurements, sampling policy and certifications.",
		Compatibility: manifest.Compatibility{
			ExperienceKinds: []string{"catalog", "marketplace"},
			Channels:        []string{"web"},
			SiteCreatorAPI:  ">=1.0.0 <2.0.0",
			Runtime:         ">=1.0.0 <2.0.0",
		},
		Requires: []manifest.Dependency{{Key: PackKey, Range: "^1.0.0"}},
		Provides: manifest.Content{
			Schemas:     []string{"textile.fabric-product", "textile.inquiry"},
			Tools:       []string{"textile.product.validate", "textile.catalog.search"},
			Components:  []string{"textile.fabric-spec", "textile.sample-request"},
			Permissions: []string{"textile.public.read"},
		},
	}
}

// RegisterIn 在显式 Registry 中注册通用 Pack 与纺织子 Pack，返回通用 Pack 的 Digest。
func RegisterIn(reg *registry.Registry) (string, error) {
	if reg == nil {
		return "", errNilRegistry
	}
	if err := reg.Register(Manifest()); err != nil {
		return "", err
	}
	if err := reg.Register(TextileManifest()); err != nil {
		return "", err
	}
	return Manifest().Digest(), nil
}

var errNilRegistry = errors.New("b2bcatalog: registry is required")
