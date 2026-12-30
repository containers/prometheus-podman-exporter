package pdcs

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.podman.io/image/v5/docker/reference"
	"go.podman.io/podman/v6/pkg/domain/entities"
)

type ImageReport struct {
	images    []Image
	updateErr error
	repLock   sync.Mutex
}

// Image implements image's basic information.
type Image struct {
	ID         string
	ParentID   string
	Repository string
	Tag        string
	Created    int64
	Size       int64
	Digest     string
	Labels     map[string]string
}

// Images returns list of images (Image).
func Images(instance PodmanInstance) ([]Image, error) {
	imageRep := &instance.cache.images
	imageRep.repLock.Lock()
	defer imageRep.repLock.Unlock()

	if imageRep.updateErr != nil {
		return nil, imageRep.updateErr
	}

	images := imageRep.images

	return images, nil
}

func updateImages(ctx context.Context, instance PodmanInstance) {
	images := make([]Image, 0)
	start := time.Now()
	reports, err := instance.ImageEngine.List(ctx, entities.ImageListOptions{All: true})
	instance.health.request("image_list", start, err)

	imageRep := &instance.cache.images
	imageRep.repLock.Lock()
	defer imageRep.repLock.Unlock()

	if err != nil {
		imageRep.updateErr = err
		imageRep.images = nil

		instance.health.refresh(imageCacheName, 0, err)

		return
	}

	imageRep.updateErr = nil

	for _, rep := range reports {
		if len(rep.RepoTags) > 0 {
			for i := range len(rep.RepoTags) {
				repository, tag := repoTagDecompose(rep.RepoTags[i])

				images = append(images, Image{
					ID:         getID(rep.ID),
					ParentID:   getID(rep.ParentId),
					Repository: repository,
					Tag:        tag,
					Size:       rep.Size,
					Created:    rep.Created,
					Digest:     rep.Digest,
					Labels:     rep.Labels,
				})
			}
		} else {
			images = append(images, Image{
				ID:         getID(rep.ID),
				ParentID:   getID(rep.ParentId),
				Repository: "<none>",
				Tag:        "<none>",
				Created:    rep.Created,
				Size:       rep.Size,
				Digest:     rep.Digest,
				Labels:     rep.Labels,
			})
		}
	}

	imageRep.images = dedupImages(images)
	instance.health.refresh(imageCacheName, len(imageRep.images), nil)
}

// dedupImages drops entries that carry an identical label set. A digest-pinned
// image can hold several references that all decompose to the same repository
// and tag while sharing the image-level digest, which would otherwise emit
// duplicate identical series and fail the whole /metrics gather.
func dedupImages(images []Image) []Image {
	seen := make(map[string]struct{}, len(images))
	deduped := make([]Image, 0, len(images))

	for _, img := range images {
		key := img.ID + "\x00" + img.ParentID + "\x00" + img.Repository + "\x00" + img.Tag + "\x00" + img.Digest
		if _, ok := seen[key]; ok {
			continue
		}

		seen[key] = struct{}{}

		deduped = append(deduped, img)
	}

	return deduped
}

func repoTagDecompose(repoTags string) (string, string) {
	noneName := fmt.Sprintf("%s:%s", noneReference, noneReference)
	if repoTags == noneName {
		return noneReference, noneReference
	}

	repo, err := reference.Parse(repoTags)
	if err != nil {
		return noneReference, noneReference
	}

	named, ok := repo.(reference.Named)
	if !ok {
		return repoTags, noneReference
	}

	name := named.Name()
	if name == "" {
		name = noneReference
	}

	tagged, ok := repo.(reference.Tagged)
	if !ok {
		return name, noneReference
	}

	tag := tagged.Tag()
	if tag == "" {
		tag = noneReference
	}

	return name, tag
}
