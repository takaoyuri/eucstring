{
  description = "eucstring の開発環境";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = [
            # go.mod の go 行（1.26）に合わせる。gofmt も含む。
            pkgs.go_1_26
            pkgs.postgresql_18
          ]
          # -race は cgo を使うので C コンパイラが要る。macOS では mkShell が入れる clang を使う。
          ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [ pkgs.gcc ];

          env = {
            CGO_ENABLED = "1";
            # go.mod の go 行より新しいツールチェーンを自動で取りに行かない。
            GOTOOLCHAIN = "local";
          };
        };
      });

      formatter = forAllSystems (pkgs: pkgs.nixfmt);
    };
}
