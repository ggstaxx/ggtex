{
  description = "ggtex: TeX mathematics for ggui, typeset with RaTeX, without cgo";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;

      forAllSystems =
        f:
        lib.genAttrs [
          "x86_64-linux"
          "aarch64-linux"
          "aarch64-darwin"
        ] (system: f nixpkgs.legacyPackages.${system});

      # What a ggui window opens at run time through purego, by name. Nix
      # has no global library path for those names to resolve in, so the
      # Linux ones are listed here, as ggui's flake lists them.
      runtimeLibraries =
        pkgs:
        lib.optionals pkgs.stdenv.hostPlatform.isLinux (
          with pkgs;
          [
            libGL
            vulkan-loader
            wayland
            libxkbcommon
            libx11
            libxcursor
            libxext
            libxi
            libxinerama
            libxrandr
            libxrender
          ]
        );

      # The module, built and tested whole.
      ggtex =
        pkgs:
        # The Go that go.mod names.
        pkgs.buildGo127Module {
          pname = "ggtex";
          version = "0-unstable-${
            lib.concatStringsSep "-" [
              (lib.substring 0 4 self.lastModifiedDate)
              (lib.substring 4 2 self.lastModifiedDate)
              (lib.substring 6 2 self.lastModifiedDate)
            ]
          }";

          src = lib.fileset.toSource {
            root = ./.;
            fileset = lib.fileset.unions [
              ./go.mod
              ./go.sum
              (lib.fileset.fileFilter (file: file.hasExt "go") ./.)
              ./ratex/ratex.wasm
              (lib.fileset.fileFilter (file: file.hasExt "ttf") ./texview/fonts)
            ];
          };

          vendorHash = "sha256-mFNfXWLzygZYviS3pZJ74pNU1Xnv+18TgLBw4oT+mpU=";

          # Every package, with the viewer example, which buildGoModule leaves
          # out of its own list.
          subPackages = [
            "."
            "ratex"
            "texview"
            "examples/viewer"
          ];

          env.CGO_ENABLED = 0;

          nativeBuildInputs = lib.optionals pkgs.stdenv.hostPlatform.isLinux [ pkgs.makeWrapper ];

          # The library itself has no program: what it installs is the
          # viewer example, which a window needs the libraries above for.
          postInstall = lib.optionalString pkgs.stdenv.hostPlatform.isLinux ''
            wrapProgram $out/bin/viewer \
              --prefix LD_LIBRARY_PATH : ${lib.makeLibraryPath (runtimeLibraries pkgs)}
          '';

          meta = {
            description = "Typeset TeX mathematics in ggui apps";
            homepage = "https://github.com/ggstaxx/ggtex";
            license = lib.licenses.mit;
            mainProgram = "viewer";
            platforms = lib.platforms.linux ++ lib.platforms.darwin;
          };
        };
    in
    {
      packages = forAllSystems (pkgs: {
        default = ggtex pkgs;
      });

      # `nix flake check` builds the module and runs its tests.
      checks = forAllSystems (pkgs: {
        default = ggtex pkgs;
      });

      devShells = forAllSystems (
        pkgs:
        let
          shell =
            env:
            pkgs.mkShell (
              {
                packages = with pkgs; [
                  # The version go.mod names.
                  go_1_27
                  gopls
                  # staticcheck.
                  go-tools
                ];

                # What the viewer example draws with: the binaries go
                # builds have no run path, so the shell lends them the
                # libraries.
                LD_LIBRARY_PATH = lib.makeLibraryPath (runtimeLibraries pkgs);
              }
              // env
            );
        in
        {
          default = shell { };
          # `nix develop .#build`: what ratex/build/build.sh runs. nixpkgs'
          # rustc has the wasm32 target, and links it with lld.
          build = pkgs.mkShell {
            packages = with pkgs; [
              cargo
              rustc
              lld
            ];
          };
        }
      );

      formatter = forAllSystems (pkgs: pkgs.nixfmt);
    };
}
