package catalog

// Feed is the versioned document accepted from an external catalog source.
// Its providers/models/regions are overlaid on top of the local resource
// catalog by matching IDs.
type Feed struct {
	Version   string                `json:"version"`
	Providers []ProviderCatalogItem `json:"providers"`
	Models    []ModelCatalogItem    `json:"models"`
	Regions   []RegionCatalogItem   `json:"regions"`
}

// Merge overlays feed onto base by ID while preserving base order; new items
// are appended. Inputs are not mutated and nested slices are cloned.
func Merge(base, feed ResourceCatalogView) ResourceCatalogView {
	providers := mergeProviders(base.Providers, feed.Providers)
	models := mergeModels(base.Models, feed.Models)
	regions := mergeRegions(base.Regions, feed.Regions)
	return ResourceCatalogView{Providers: providers, Models: models, Regions: regions}
}

func mergeProviders(base, overlay []ProviderCatalogItem) []ProviderCatalogItem {
	result := make([]ProviderCatalogItem, 0, len(base)+len(overlay))
	index := map[string]int{}
	for _, item := range base {
		index[item.ID] = len(result)
		result = append(result, item)
	}
	for _, item := range overlay {
		if i, ok := index[item.ID]; ok {
			result[i] = item
			continue
		}
		index[item.ID] = len(result)
		result = append(result, item)
	}
	return result
}

func mergeModels(base, overlay []ModelCatalogItem) []ModelCatalogItem {
	result := make([]ModelCatalogItem, 0, len(base)+len(overlay))
	index := map[string]int{}
	for _, item := range base {
		index[item.ID] = len(result)
		result = append(result, cloneModel(item))
	}
	for _, item := range overlay {
		cloned := cloneModel(item)
		if i, ok := index[item.ID]; ok {
			result[i] = cloned
			continue
		}
		index[item.ID] = len(result)
		result = append(result, cloned)
	}
	return result
}

func mergeRegions(base, overlay []RegionCatalogItem) []RegionCatalogItem {
	result := make([]RegionCatalogItem, 0, len(base)+len(overlay))
	index := map[string]int{}
	for _, item := range base {
		index[item.ID] = len(result)
		result = append(result, item)
	}
	for _, item := range overlay {
		if i, ok := index[item.ID]; ok {
			result[i] = item
			continue
		}
		index[item.ID] = len(result)
		result = append(result, item)
	}
	return result
}

func cloneModel(item ModelCatalogItem) ModelCatalogItem {
	item.Capabilities = append([]string(nil), item.Capabilities...)
	if item.ContextWindow != nil {
		value := *item.ContextWindow
		item.ContextWindow = &value
	}
	return item
}

// CloneView deep-copies a catalog view so callers cannot mutate cached state.
func CloneView(view ResourceCatalogView) ResourceCatalogView {
	cloned := Merge(ResourceCatalogView{}, view)
	cloned.Version = view.Version
	cloned.Digest = view.Digest
	cloned.Source = view.Source
	return cloned
}
