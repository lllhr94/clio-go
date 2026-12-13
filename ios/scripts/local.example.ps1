# Copy to ios/scripts/local.ps1 (ignored by git) and fill in what differs on
# this machine. Everything here is local: never commit it.

# $Distro = "clio-ios-nvme"
# $DistroUser = "lab"
# $DevEnv = "E:\AI\开发环境"

# The test bundle id the app is installed under. Empty: iphone_ctl.py reads it
# from the provisioning profile in $DevEnv\certs (the signing step rewrites
# CFBundleIdentifier to that same id).
# $BundleId = ""

# A specific iPhone; empty means the first one on USB.
# $Udid = ""

# Where device screenshots go. Keep it outside the repo: they show personal data.
# $DefaultOutDir = Join-Path $env:LOCALAPPDATA "clio-v2\shots"
