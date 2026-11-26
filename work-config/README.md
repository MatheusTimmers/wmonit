# Config do note do trabalho (Windows)

Cópia da configuração usada com o wmonit no trabalho. Os tokens ficam vazios.
O nvim e o mod `prefix` do Herdr app estão no repositório `dotfiles`.

| Pasta aqui   | Destino no Windows                  |
| ------------ | ----------------------------------- |
| `wmonit/`    | `%USERPROFILE%\.config\wmonit\`     |
| `herdr/`     | `%APPDATA%\herdr\`                  |
| `herdr-core/`| `%APPDATA%\herdr-core\`             |
| `herdr-app/` | `%USERPROFILE%\.config\herdr-app\`  |

`changes-edited` e `files-edited` são os mods `changes` e `files` do Herdr app
0.1.18 com o polling do git de 10 s trocado por 60 s, para o antivírus não
checar um processo novo a cada 10 s. O layout `wmonit` usa esses dois. Ao
atualizar o Herdr app, copiar de novo os mods de fábrica e trocar o `10000`
por `60000` nas quatro linhas de `pollAt`.

`herdr/plugins.json` não está aqui: ele sai do `wmonit herdr-plugin install`.
