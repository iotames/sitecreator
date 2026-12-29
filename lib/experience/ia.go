package experience

import (
	"fmt"
	"strings"
)

// InformationArchitecture 是 Route、Resource、导航、搜索面与外部目标组成的信息节点图。
type InformationArchitecture struct {
	Routes          []Route           `json:"routes,omitempty"`
	Resources       []Resource        `json:"resources,omitempty"`
	Navigation      []NavigationGroup `json:"navigation,omitempty"`
	SearchSurfaces  []SearchSurface   `json:"search_surfaces,omitempty"`
	ExternalTargets []ExternalTarget  `json:"external_targets,omitempty"`
}

// Route 是确定的渠道内路径，可归属父路由、资源并关联旅程。
type Route struct {
	Key         string   `json:"key"`
	Path        string   `json:"path"`
	Title       string   `json:"title,omitempty"`
	ParentKey   string   `json:"parent_key,omitempty"`
	ResourceKey string   `json:"resource_key,omitempty"`
	Channel     Channel  `json:"channel,omitempty"`
	Locales     []string `json:"locales,omitempty"`
	JourneyKeys []string `json:"journey_keys,omitempty"`
}

// Resource 是路由背后的内容/数据资源。
type Resource struct {
	Key            string `json:"key"`
	Kind           string `json:"kind"`
	SchemaRef      string `json:"schema_ref,omitempty"`
	ContentTypeRef string `json:"content_type_ref,omitempty"`
	LocaleScoped   bool   `json:"locale_scoped,omitempty"`
}

// NavigationGroup 是层级导航分组。
type NavigationGroup struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	ParentKey string   `json:"parent_key,omitempty"`
	RouteKeys []string `json:"route_keys,omitempty"`
	Order     int      `json:"order,omitempty"`
}

// SearchSurface 描述可搜索的 Route 集合与字段。
type SearchSurface struct {
	Key          string   `json:"key"`
	RouteKeys    []string `json:"route_keys,omitempty"`
	ResourceKeys []string `json:"resource_keys,omitempty"`
	Fields       []string `json:"fields,omitempty"`
}

// ExternalTarget 是站点外的信息目标（只做引用，不抓取）。
type ExternalTarget struct {
	Key         string `json:"key"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
}

func routeKeySet(routes []Route) map[string]bool {
	out := make(map[string]bool, len(routes))
	for _, route := range routes {
		out[route.Key] = true
	}
	return out
}

func resourceKeySet(resources []Resource) map[string]bool {
	out := make(map[string]bool, len(resources))
	for _, resource := range resources {
		out[resource.Key] = true
	}
	return out
}

func validateInformationArchitecture(ia InformationArchitecture, journeySet, capabilitySet map[string]bool, channels []Channel, locales []string) error {
	_ = capabilitySet
	routeSet := routeKeySet(ia.Routes)
	resourceSet := resourceKeySet(ia.Resources)
	channelSet := make(map[Channel]bool, len(channels))
	for _, channel := range channels {
		channelSet[channel] = true
	}
	localeSet := make(map[string]bool, len(locales))
	for _, locale := range locales {
		localeSet[locale] = true
	}
	if err := validateKeys("resource", resourceKeyList(ia.Resources)); err != nil {
		return err
	}
	for _, resource := range ia.Resources {
		if strings.TrimSpace(resource.Kind) == "" {
			return fmt.Errorf("experience: resource %q requires a kind", resource.Key)
		}
	}
	if err := validateKeys("route", routeKeyList(ia.Routes)); err != nil {
		return err
	}
	paths := make(map[string]string, len(ia.Routes))
	for _, route := range ia.Routes {
		if !strings.HasPrefix(route.Path, "/") {
			return fmt.Errorf("experience: route %q path must start with /", route.Key)
		}
		if route.Channel != "" && !channelSet[route.Channel] {
			return fmt.Errorf("experience: route %q uses channel %q outside blueprint channels", route.Key, route.Channel)
		}
		scopeKey := string(route.Channel) + " " + route.Path
		if existing, ok := paths[scopeKey]; ok {
			return fmt.Errorf("experience: duplicate route path %q (routes %q and %q)", route.Path, existing, route.Key)
		}
		paths[scopeKey] = route.Key
		if route.ParentKey != "" {
			if !routeSet[route.ParentKey] {
				return fmt.Errorf("experience: route %q references unknown parent %q", route.Key, route.ParentKey)
			}
			if route.ParentKey == route.Key {
				return fmt.Errorf("experience: route %q cannot be its own parent", route.Key)
			}
		}
		if route.ResourceKey != "" && !resourceSet[route.ResourceKey] {
			return fmt.Errorf("experience: route %q references unknown resource %q", route.Key, route.ResourceKey)
		}
		for _, key := range route.JourneyKeys {
			if !journeySet[key] {
				return fmt.Errorf("experience: route %q references unknown journey %q", route.Key, key)
			}
		}
		if err := validateStringValues("route locale", route.Locales, validLocale); err != nil {
			return err
		}
		for _, locale := range route.Locales {
			if len(localeSet) > 0 && !localeSet[locale] {
				return fmt.Errorf("experience: route %q locale %q is outside blueprint locales", route.Key, locale)
			}
		}
	}
	if err := detectParentCycle("route", ia.Routes); err != nil {
		return err
	}
	if err := validateKeys("navigation", navigationKeyList(ia.Navigation)); err != nil {
		return err
	}
	for _, group := range ia.Navigation {
		if strings.TrimSpace(group.Label) == "" {
			return fmt.Errorf("experience: navigation %q requires a label", group.Key)
		}
		if group.ParentKey != "" {
			if !navigationKeySet(ia.Navigation)[group.ParentKey] {
				return fmt.Errorf("experience: navigation %q references unknown parent %q", group.Key, group.ParentKey)
			}
			if group.ParentKey == group.Key {
				return fmt.Errorf("experience: navigation %q cannot be its own parent", group.Key)
			}
		}
		for _, key := range group.RouteKeys {
			if !routeSet[key] {
				return fmt.Errorf("experience: navigation %q references unknown route %q", group.Key, key)
			}
		}
	}
	if err := detectNavigationCycle(ia.Navigation); err != nil {
		return err
	}
	if err := validateKeys("search surface", searchSurfaceKeys(ia.SearchSurfaces)); err != nil {
		return err
	}
	for _, surface := range ia.SearchSurfaces {
		for _, key := range surface.RouteKeys {
			if !routeSet[key] {
				return fmt.Errorf("experience: search surface %q references unknown route %q", surface.Key, key)
			}
		}
		for _, key := range surface.ResourceKeys {
			if !resourceSet[key] {
				return fmt.Errorf("experience: search surface %q references unknown resource %q", surface.Key, key)
			}
		}
		if len(surface.Fields) == 0 {
			return fmt.Errorf("experience: search surface %q requires fields", surface.Key)
		}
	}
	if err := validateKeys("external target", externalTargetKeys(ia.ExternalTargets)); err != nil {
		return err
	}
	for _, target := range ia.ExternalTargets {
		if !strings.HasPrefix(target.URL, "https://") && !strings.HasPrefix(target.URL, "http://") {
			return fmt.Errorf("experience: external target %q requires an http(s) url", target.Key)
		}
	}
	return nil
}

func routeKeyList(items []Route) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

func resourceKeyList(items []Resource) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

func navigationKeyList(items []NavigationGroup) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

func navigationKeySet(items []NavigationGroup) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item.Key] = true
	}
	return out
}

func searchSurfaceKeys(items []SearchSurface) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

func externalTargetKeys(items []ExternalTarget) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Key)
	}
	return out
}

func detectParentCycle(kind string, routes []Route) error {
	parents := make(map[string]string, len(routes))
	for _, route := range routes {
		parents[route.Key] = route.ParentKey
	}
	for _, route := range routes {
		seen := map[string]bool{route.Key: true}
		parent := route.ParentKey
		for parent != "" {
			if seen[parent] {
				return fmt.Errorf("experience: %s cycle detected at %q", kind, route.Key)
			}
			seen[parent] = true
			parent = parents[parent]
		}
	}
	return nil
}

func detectNavigationCycle(groups []NavigationGroup) error {
	parents := make(map[string]string, len(groups))
	for _, group := range groups {
		parents[group.Key] = group.ParentKey
	}
	for _, group := range groups {
		seen := map[string]bool{group.Key: true}
		parent := group.ParentKey
		for parent != "" {
			if seen[parent] {
				return fmt.Errorf("experience: navigation cycle detected at %q", group.Key)
			}
			seen[parent] = true
			parent = parents[parent]
		}
	}
	return nil
}
