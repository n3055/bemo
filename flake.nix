{
  description = "Bemo AI Assistant";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";
  };

  outputs = { self, nixpkgs }:
  let
    system = "x86_64-linux";

    pkgs = import nixpkgs {
      inherit system;
    };

  in {

    devShells.${system}.default =
      pkgs.mkShell {

        packages = with pkgs; [

          go

          git

          ffmpeg

          sox

          wget

          curl

          pkg-config

          portaudio

          cmake

          ninja

          gcc

          gnumake

          piper-tts

        ];

      };

  };
}
