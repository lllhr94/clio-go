# Sourced by the WSL MyGo build after it extracts the clio-go archive.
reading_root=$PWD
cd probes/ios-deps
cp "$reading_root/main.go" "$reading_root/mygo.json" .
mkdir -p testdata
cp "$reading_root/testdata/reading-sample.md" testdata/

for variant in baseline pi sqlite tsnet all; do
    case $variant in
        baseline) tags=ts_omit_logtail ;;
        all) tags=ts_omit_logtail,probe_pi,probe_sqlite,probe_tsnet ;;
        *) tags=ts_omit_logtail,probe_$variant ;;
    esac

    if [[ $variant == pi ]]; then
        # Mount the checks in the copied reading sample, leaving the baseline
        # and the repository's normal reading sample source untouched.
        python3 - <<'PY'
from pathlib import Path

main = Path('main.go')
source = main.read_text()
anchor = '\tui.Column().Style(page).Children(func() {\n'
if source.count(anchor) != 1:
    raise SystemExit('Expected exactly one reading sample page column')
main.write_text(source.replace(anchor, anchor + '\t\tshowDependencyChecks()\n'))
PY
    fi

    echo "Building $variant (-tags=$tags)"
    time GOFLAGS="-mod=readonly -tags=$tags" mygo build -platform ios
    mkdir -p "$work/apps/$variant"
    app="$work/apps/$variant/Clio Reading Probe.app"
    mv 'dist/ios-arm64/Clio Reading Probe.app' "$app"
    verify_app "$app"
done
