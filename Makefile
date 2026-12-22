# Packaging targets for the osgo managed package (package alias "Thunder"),
# which holds GoBridge, the thunder and go LWCs, and Thunder_Settings__c from
# salesforce/.
#
#   make package-version VERSION=0.6.0   create a beta package version
#   make install-package ORG=<alias>     install it in an org to try it
#   make release                         promote it and point the thunder CLI at it
#
# DEVHUB is the Dev Hub that owns the package; it defaults to sf's
# target-dev-hub setting.

PACKAGE := Thunder
PACKAGE_DIR := salesforce
WAIT := 30
MAIN_GO := cmd/thunder/main.go

DEVHUB ?=
devhub_flag = $(if $(DEVHUB),--target-dev-hub $(DEVHUB))

# The package version to install or release: an 04t Id or a Thunder@ alias.
# It defaults to the alias sf added last to sfdx-project.json, which is the
# version package-version created most recently.
PACKAGE_VERSION ?= $(shell jq -r '[.packageAliases | to_entries[] | select(.key | startswith("$(PACKAGE)@"))] | last | .key // empty' sfdx-project.json)

.PHONY: test apex-test package-version install-package release package-versions

test:
	go test ./...

apex-test:
	aer test $(PACKAGE_DIR)

# Creates a beta version numbered $(VERSION).<build>, running the package's
# Apex tests in the build org for code coverage. sf records the new version
# in sfdx-project.json as $(PACKAGE)@$(VERSION)-<build>.
package-version:
	@test -n "$(VERSION)" || { echo 'Set VERSION, for example: make package-version VERSION=0.6.0' >&2; exit 1; }
	sf package version create \
		--package $(PACKAGE) \
		--path $(PACKAGE_DIR) \
		--version-number $(VERSION).NEXT \
		--version-name $(VERSION) \
		--installation-key-bypass \
		--code-coverage \
		--wait $(WAIT) \
		$(devhub_flag)

# Installs PACKAGE_VERSION in ORG. A beta version can only be installed in a
# scratch org or sandbox.
install-package:
	@test -n "$(ORG)" || { echo 'Set ORG, for example: make install-package ORG=my-sandbox' >&2; exit 1; }
	@test -n "$(PACKAGE_VERSION)" || { echo 'No package version found; set PACKAGE_VERSION' >&2; exit 1; }
	sf package install \
		--package $(PACKAGE_VERSION) \
		--target-org $(ORG) \
		--security-type AllUsers \
		--wait $(WAIT) \
		--no-prompt

# Promotes PACKAGE_VERSION so it can be installed in production orgs, then
# sets osgoPackageVersionId in the thunder CLI to its 04t Id. Promotion
# cannot be undone.
release:
	@test -n "$(PACKAGE_VERSION)" || { echo 'No package version found; set PACKAGE_VERSION' >&2; exit 1; }
	sf package version promote --package $(PACKAGE_VERSION) --no-prompt $(devhub_flag)
	@id=$$(jq -r --arg v '$(PACKAGE_VERSION)' '.packageAliases[$$v] // $$v' sfdx-project.json); \
	case "$$id" in 04t*) ;; *) echo "Could not find the 04t Id of $(PACKAGE_VERSION)" >&2; exit 1;; esac; \
	sed -i "s/^var osgoPackageVersionId = \".*\"/var osgoPackageVersionId = \"$$id\"/" $(MAIN_GO); \
	grep -q "osgoPackageVersionId = \"$$id\"" $(MAIN_GO) || { echo "Could not set osgoPackageVersionId in $(MAIN_GO)" >&2; exit 1; }; \
	echo "Set osgoPackageVersionId to $$id ($(PACKAGE_VERSION)) in $(MAIN_GO)"

package-versions:
	sf package version list --packages $(PACKAGE) --order-by CreatedDate $(devhub_flag)
