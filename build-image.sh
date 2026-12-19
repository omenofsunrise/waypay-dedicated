set -eu
cd "$(dirname "$0")"
export DEDICATED_PROJECT="$PWD"
ui=${DEDICATED_UI_SOURCE:-../waypay-dedicated-frontend}
npm ci --prefix "$ui" --no-audit --no-fund
npm run build:dedicated --prefix "$ui"
docker buildx build "$@" .
