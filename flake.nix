{
  description = "eucstring の開発環境";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    # nixos-26.11 は x86_64-darwin に対応しないので、x86_64-darwin だけ 26.05 を使う。
    nixpkgs-x86_64-darwin.url = "github:NixOS/nixpkgs/nixos-26.05";
  };

  outputs =
    { nixpkgs, nixpkgs-x86_64-darwin, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      pkgsFor =
        system:
        if system == "x86_64-darwin" then
          nixpkgs-x86_64-darwin.legacyPackages.${system}
        else
          nixpkgs.legacyPackages.${system};
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f (pkgsFor system));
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
