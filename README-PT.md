# ISPMan

Plataforma multi-provedor para gestão de assinantes e provisionamento FreeRADIUS 3 escrita em Go com PostgreSQL.

## Destaques

- Multi-provedor dinâmico em banco de dados substituindo arquivos PHP duplicados e tabelas separadas por provedor
- Formatação configurável de usuário RADIUS por provedor (`plain`, `prefix` ou `realm`) com re-sincronização completa em um clique
- Transações atômicas no PostgreSQL mantendo ciclo de vida (`active`, `blocked`, `canceled`) sincronizado com `radcheck`/`radreply`/`radusergroup`
- Gestão de IP fixo (`Framed-IP-Address`) e grupos de banda (`radgroupreply`) sincronizados diretamente com o FreeRADIUS 3
- Doze relatórios gerenciais com detalhamento filtrável, ficha de conexão dinâmica por provedor e sessões on-line via `radacct`
- Controle de acesso por perfil (`viewer`, `attendant`, `manager`, `admin`, `superadmin`) com hash bcrypt e sessões no servidor
- Stack Docker Compose pronta em camadas separadas (`postgres`, `ispman`, `freeradius`)

## Pré-requisitos

- **Go 1.26+** — necessário para compilar a partir do código-fonte sem Docker
- **Docker & Docker Compose** — necessário para rodar a stack completa PostgreSQL + ISPMan + FreeRADIUS 3

## Instalação

### Compilar a partir do Código-Fonte

```bash
git clone https://github.com/carlosrabelo/ispman.git
cd ispman
make build
```

Instale em `~/.local/bin` (padrão) ou defina `PREFIX` para um caminho customizado. Para instalação global no sistema utilize o `.deb`:

```bash
make install
make uninstall
make package
sudo dpkg -i dist/*.deb
```

### Executar com Docker Compose

```bash
cp .env.example .env
make docker-up
```

## Início Rápido

```bash
make docker-up
# Acesse http://localhost:8080 e entre com admin / admin123
make radtest USER=joao PASS=secret
```

## Uso

### Subir a stack e verificar saúde

```bash
make docker-up
curl -sf http://localhost:8080/healthz
```

### Testar autenticação no FreeRADIUS

```bash
make radtest USER=pn.maria PASS=12345678
```

### Usar a API REST JSON

```bash
curl -u admin:admin123 http://localhost:8080/api/v1/providers
curl -u admin:admin123 -H "X-Provider-ID: 1" http://localhost:8080/api/v1/subscribers
```

## Configuração

Copie `.env.example` para `.env` e ajuste conforme necessário:

```dotenv
HTTP_ADDR=:8080
POSTGRES_USER=ispman
POSTGRES_PASSWORD=ispman_secret
POSTGRES_DB=ispman
DATABASE_URL=postgres://ispman:ispman_secret@localhost:5432/ispman?sslmode=disable
SESSION_SECRET=change-me-in-production-use-random-32-bytes
AUTO_MIGRATE=true
SEED_DEMO=true
FREERADIUS_DEFAULT_SECRET=testing123
```

## Estrutura do Projeto

```text
ispman/
├── cmd/ispman/      # Ponto de entrada enxuto em Go
├── internal/
│   ├── auth/        # Hash bcrypt e tokens de sessão
│   ├── config/      # Leitura de configuração via ambiente
│   ├── db/          # Migrations PostgreSQL + FreeRADIUS 3 e seeder
│   ├── domain/      # Modelos multi-provedor, regras de identidade e RBAC
│   ├── radius/      # Motor de sincronização FreeRADIUS 3 (radcheck/radreply/radusergroup)
│   ├── store/       # Consultas e transações parametrizadas PostgreSQL
│   └── web/         # Servidor HTTP, templates HTML, estáticos e API REST
docker/freeradius/   # Configuração SQL PostgreSQL e Dockerfile do FreeRADIUS 3
bin/                 # Binários compilados (ignorados no git)
.make/               # Scripts de build, teste, instalação e empacotamento
```

## Desenvolvimento

```bash
make build           # Compilar binário em bin/ispman
make test            # Executar todos os testes unitários
make quality         # Formatar e validar o código Go
make install         # Instalar binário em ~/.local/bin
make uninstall       # Remover de ~/.local/bin
make package         # Gerar .deb em dist/ (binário em /usr/bin)
make deb             # Atalho para package
make docker-up       # Subir stack PostgreSQL, ISPMan e FreeRADIUS 3
```

## Licença

Este projeto está licenciado sob a Licença MIT — veja [LICENSE](LICENSE) para detalhes.
