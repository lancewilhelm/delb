# Dictionary data

`wordnet.zip` holds the definitions of [Open English WordNet 2026](https://github.com/globalwordnet/english-wordnet/releases/tag/2026-edition), rearranged so that Delb can look up one word quickly. It keeps up to eight senses for each part of speech, with one unquoted example, and leaves out the links between words.

To update it, download the `-json.zip` file of a release, unpack it, and run:

```sh
go run ./internal/dictionary/build <directory with the .json files>
```

## Licenses

The data is not covered by Delb's MIT license.

Open English WordNet is copyright (c) 2019-present, The Open English WordNet Team, and is licensed under the [Creative Commons Attribution 4.0 International License](https://creativecommons.org/licenses/by/4.0/). It is derived from Princeton WordNet. [`WORDNET_LICENSE.txt`](WORDNET_LICENSE.txt) has the notice of both, and the generator puts a copy in the archive so that it ships with the binary.
