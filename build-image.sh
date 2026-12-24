set -eu
cd "$(dirname "$0")"
export DEDICATED_PROJECT="$PWD"
ui=${DEDICATED_UI_SOURCE:-web}
npm ci --prefix "$ui" --no-audit --no-fund
if [ "$ui" = web ]; then npm run build --prefix web; else npm run build:dedicated --prefix "$ui"; fi
docker buildx build "$@" .
