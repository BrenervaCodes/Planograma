# Projeto Planograma Local

Aplicacao React + Vite para cadastro de lojas, equipamentos, produtos e edicao visual de planogramas.

## Rodar localmente

```powershell
npm install
npm run dev
```

O script `dev` usa `vite --open`, entao o navegador deve abrir automaticamente.

## Preparar Git no Windows

Para conseguir comitar pelo VS Code, o Git precisa estar instalado no Windows.

Baixe e instale:

https://git-scm.com/download/win

Depois feche e abra novamente o VS Code e o terminal. Confira:

```powershell
git --version
```

## Criar o repositorio local

Dentro desta pasta:

```powershell
git init
git add .
git commit -m "Versao inicial do projeto planograma"
git branch -M main
```

## Enviar para o GitHub

Crie um repositorio vazio no GitHub. Depois rode, trocando `SEU-USUARIO` e `SEU-REPOSITORIO`:

```powershell
git remote add origin https://github.com/SEU-USUARIO/SEU-REPOSITORIO.git
git push -u origin main
```

## Criar branch de homologacao

```powershell
git checkout -b homologacao
git push -u origin homologacao
```

Para voltar para a branch principal:

```powershell
git checkout main
```

## Comitar pelo VS Code

1. Abra esta pasta no VS Code.
2. Clique no icone Source Control na lateral esquerda.
3. Revise os arquivos alterados.
4. Escreva a mensagem do commit.
5. Clique em Commit.
6. Clique em Sync Changes ou Push para enviar ao GitHub.

Se o VS Code pedir login no GitHub, entre com sua conta e autorize.
