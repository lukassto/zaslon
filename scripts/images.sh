# shellcheck shell=bash
# Sourced by the Docker scripts: reads the pinned images of images.env and
# builds full references with the registry of ZASLON_IMAGE_REGISTRY, by default
# the IMAGE_REGISTRY of images.env. Keeps to bash 3.2.
_images_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=scripts/images.env
. "$_images_dir/images.env"
unset _images_dir

# image_ref prints the full reference of one image of images.env.
image_ref() {
  printf '%s/%s\n' "${ZASLON_IMAGE_REGISTRY:-$IMAGE_REGISTRY}" "$1"
}
