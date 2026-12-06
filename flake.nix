{
  description = "pillbox: a bash prompt drawn as a row of coloured pills";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      forAllSystems =
        f:
        nixpkgs.lib.genAttrs [ "x86_64-linux" "aarch64-linux" ] (
          system: f nixpkgs.legacyPackages.${system}
        );
    in
    {
      packages = forAllSystems (pkgs: {
        default = pkgs.buildGoModule {
          pname = "pillbox";
          version = "0.1.0";
          src = self;
          vendorHash = null;
          meta = {
            description = "A bash prompt drawn as a row of coloured pills";
            homepage = "https://github.com/ewtodd/pillbox";
            license = pkgs.lib.licenses.mit;
            mainProgram = "pillbox";
          };
        };
      });

      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = [
            pkgs.go
            pkgs.gopls
            pkgs.git
          ];
          shellHook = ''
            # Keep Go's module cache and installed binaries out of plain `ls $HOME`.
            # GOCACHE already defaults to the hidden ~/.cache/go-build.
            export GOPATH="$HOME/.go"
            export GOMODCACHE="$GOPATH/pkg/mod"
          '';
        };
      });
    };
}
