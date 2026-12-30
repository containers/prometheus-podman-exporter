package pdcs

import "context"

var (
	UpdateImages       = func(i PodmanInstance) { updateImages(context.Background(), i) }
	DedupImages        = dedupImages
	UpdateDiskUsage    = func(i PodmanInstance) { updateDiskUsage(context.Background(), i) }
	SummarizeDiskUsage = summarizeDiskUsage
	StoreContainerSize = storeContainerSize
)

// CachedContainerSize returns the cached rw and rootfs size of a container.
func CachedContainerSize(instance PodmanInstance, id string) (int64, int64, bool) {
	size, ok := instance.cache.sizes.load()[getID(id)]
	return size.rwSize, size.rootFsSize, ok
}
