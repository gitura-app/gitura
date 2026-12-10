{
  description = "gitura — GitHub PR review desktop application";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
        fs = pkgs.lib.fileset;

        version = "2.2.0"; # x-release-please-version

        # Fetch bun frontend dependencies as a fixed-output derivation.
        # After updating dependencies, recompute with:
        #   nix build .#packages.<system>.frontendDeps 2>&1 | grep "got:"
        frontendDeps = pkgs.stdenv.mkDerivation {
          name = "gitura-frontend-deps-${version}";
          src = fs.toSource {
            root = ./frontend;
            fileset = fs.unions [ ./frontend/package.json ./frontend/bun.lock ];
          };

          nativeBuildInputs = [ pkgs.bun ];

          dontBuild = true;
          # patchShebangs would bake /nix/store paths into a fixed-output derivation.
          dontFixup = true;

          installPhase = ''
            export HOME=$(mktemp -d)
            bun install --frozen-lockfile
            cp -r node_modules $out
          '';

          outputHashMode = "recursive";
          outputHashAlgo = "sha256";
          outputHash = "sha256-RndNGGyAmgoR1+RoJpQ0G+DuCPdAYDEMnil9TN+GAR8=";
        };

        # Build the Vue/Vite frontend and expose the dist directory.
        frontend = pkgs.stdenv.mkDerivation {
          name = "gitura-frontend-${version}";
          src = fs.toSource {
            root = ./frontend;
            fileset = fs.difference ./frontend
              (fs.fileFilter (f: pkgs.lib.hasSuffix ".spec.ts" f.name) ./frontend);
          };

          nativeBuildInputs = [ pkgs.bun pkgs.nodejs ];

          buildPhase = ''
            cp -rT ${frontendDeps} node_modules
            chmod -R +w node_modules
            patchShebangs node_modules
            bun run build
          '';

          installPhase = ''
            cp -r dist $out
          '';
        };

        # Shared by every package's Go modules derivation, so a dependency bump is one hash update.
        # Compute by running: nix build .#packages.<system>.default 2>&1 | grep "got:"
        vendorHash = "sha256-pryChmihmT0u3acN4pj8Th5m1YFdy/2j2bx1aT7C2sA=";

        # Only what `go build` reads, so docs, landing/, press/ and frontend edits don't rebuild the Go side.
        goSrc = fs.toSource {
          root = ./.;
          fileset = fs.unions [
            ./go.mod
            ./go.sum
            ./build/appicon.png
            (fs.fileFilter (f: f.hasExt "go" && !pkgs.lib.hasSuffix "_test.go" f.name) ./.)
          ];
        };

        # Go names the binary after the module, `app`.
        renameBinary = ''
          mv $out/bin/app $out/bin/gitura
        '';

        # Native build inputs required for CGO compilation.
        nativeBuildInputs = [ pkgs.pkg-config ]
          ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [
            pkgs.webkitgtk_6_0.dev
            pkgs.gtk4.dev
            pkgs.libsecret.dev
            pkgs.glib.dev
          ];

        # Runtime build inputs (native libraries linked into the binary).
        buildInputs = pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [
          pkgs.webkitgtk_6_0
          pkgs.libsecret
          pkgs.gtk4
          pkgs.glib
          # WebKitGTK paints nothing when no GSettings schemas are found (e.g. launched from a desktop entry).
          pkgs.gsettings-desktop-schemas
          # WebKitGTK's TLS backend; without it every https image the webview loads directly (e.g. shields.io badges) breaks.
          pkgs.glib-networking
        ];
      in
      {
        packages = {
          default = pkgs.buildGo127Module {
            pname = "gitura";
            inherit version;

            src = goSrc;
            inherit vendorHash;
            subPackages = [ "." ];

            # CI runs the suite (with -race).
            doCheck = false;

            inherit buildInputs;
            nativeBuildInputs = nativeBuildInputs
              ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [ pkgs.copyDesktopItems pkgs.wrapGAppsHook4 ];

            # Copy the pre-built frontend assets so //go:embed picks them up.
            preBuild = ''
              mkdir -p frontend
              cp -r ${frontend} frontend/dist
            '';

            env.CGO_ENABLED = "1";

            tags = [ "production" ];

            ldflags = [ "-s" "-w" ];

            desktopItems = pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [
              (pkgs.makeDesktopItem {
                name = "gitura";
                exec = "gitura";
                icon = "gitura";
                desktopName = "Gitura";
                genericName = "GitHub PR Review";
                comment = "Review GitHub pull requests";
                categories = [ "Development" "RevisionControl" ];
              })
            ];

            # 1024px has no hicolor size dir; pixmaps is the loaders' fallback.
            postInstall = renameBinary + pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux ''
              install -Dm644 build/appicon.png $out/share/pixmaps/gitura.png
            '';

            meta = with pkgs.lib; {
              description = "GitHub PR review desktop application built with Wails v3 + Vue 3";
              homepage = "https://github.com/gitura-app/gitura";
              mainProgram = "gitura";
              platforms = platforms.linux ++ platforms.darwin;
            };
          };

          # `gitura mcp [login] --server URL` and `gitura inbox --server URL` only, for headless hosts: no Wails, GTK, frontend or landing page.
          bridge = pkgs.buildGo127Module {
            pname = "gitura-bridge";
            inherit version vendorHash;

            src = goSrc;
            subPackages = [ "." ];

            env.CGO_ENABLED = "0";
            tags = [ "bridge" ];
            ldflags = [ "-s" "-w" ];
            doCheck = false;

            postInstall = renameBinary;

            meta = with pkgs.lib; {
              description = "gitura's remote MCP bridge for headless hosts";
              homepage = "https://github.com/gitura-app/gitura";
              mainProgram = "gitura";
              platforms = platforms.linux ++ platforms.darwin;
            };
          };
        };

        devShells.default = import ./shell.nix { inherit pkgs; };
      }
    );
}
