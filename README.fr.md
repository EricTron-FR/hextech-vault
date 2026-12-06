# Hextech Vault

[English](README.md) · Français

**Gestionnaire de collection Riftbound à héberger chez soi : suivi des cartes, des prix et des
decks.** Hextech Vault gère tes cartes **Riftbound** (le jeu de cartes League of Legends) : ce que
tu possèdes carte par carte, ce qu'il te manque pour finir un set, ce que ta collection vaut d'après
les prix Cardmarket, tes decks et tes parties — sans compte, sans cloud, sur une Raspberry Pi ou
n'importe quelle machine Linux.

Scanner de cartes · avancement des sets · historique et alertes de prix Cardmarket · classeurs ·
decks avec contrôle de validité tournoi · plans de réserve · suivi des parties · traduction des
cartes (chinois / anglais) · installable sur le téléphone · interface en français et en anglais.

![Tableau de bord](docs/screenshots/fr/dashboard.jpg)

> Projet personnel, non affilié à Riot Games ni à Cardmarket. Les captures viennent d'une
> collection de démonstration.

## Ce que ça fait

**Suivre un set jusqu'au bout.** Chaque set s'affiche comme un classeur : les cartes possédées,
les manquantes, le prix du full set et ce qu'il reste à payer. Le full set suit la règle des
collectionneurs : non-foil pour les communes et peu communes, foil à partir de rare.

![Détail d'un set](docs/screenshots/fr/set.jpg)

**Savoir ce que ça vaut.** Les prix viennent des fichiers publics de Cardmarket, relevés deux fois
par jour. La valeur de la collection est suivie dans le temps, en séparant ce qui vient du marché
de ce qui vient de tes ajouts, avec les hausses et les baisses du jour.

![Cours](docs/screenshots/fr/market.jpg)

**Ranger comme dans la vraie vie.** Des classeurs nommés, feuilletés par pages de 2 × 2 à 6 × 6,
avec le reflet des cartes foil. Un classeur s'exporte en image pour montrer ses cartes à échanger.

![Classeur](docs/screenshots/fr/binder.jpg)

**Construire ses decks.** Import d'une liste collée, cartes manquantes et coût pour finir le deck,
choix de l'illustration de chaque carte, courbe d'énergie par domaine, tirage de mains de départ et
chances d'ouvrir sur une carte ou une famille de cartes, mulligan compris.

Un deck est contrôlé selon les règles de tournoi (40 cartes, 12 runes, 3 champs de bataille,
domaines de la légende, cartes bannies), s'exporte en une image, garde des versions à comparer et
auxquelles revenir, des plans de réserve par adversaire et des notes. Les parties se notent en
quelques touches et se lisent en bilan par adversaire, en commençant ou en second. La liste des
decks montre les cartes que plusieurs decks se disputent.

| Le deck | Ses statistiques |
|---|---|
| ![Deck](docs/screenshots/fr/deck.jpg) | ![Statistiques du deck](docs/screenshots/fr/deck-stats.jpg) |

**Tout savoir d'une carte.** Exemplaires par finition et par langue (EN, FR, ZH), historique de
prix, alertes à la baisse (wishlist) et à la hausse (cartes possédées), lien vers Cardmarket.

![Fiche d'une carte](docs/screenshots/fr/card.jpg)

**Et sur le téléphone.** L'app s'installe sur l'écran d'accueil, scanne une carte avec l'appareil
photo, envoie une notification quand une carte voulue passe sous ton prix, et reste consultable
hors de chez toi avec les données de la dernière visite.

<p>
  <img src="docs/screenshots/fr/phone-dashboard.jpg" alt="Accueil sur téléphone" width="32%">
  <img src="docs/screenshots/fr/phone-binder.jpg" alt="Classeur sur téléphone" width="32%">
  <img src="docs/screenshots/fr/phone-deck.jpg" alt="Statistiques d'un deck sur téléphone" width="32%">
</p>

**Jouer à l'étranger.** Une carte trouvée par son nom, son numéro ou en photo se lit en chinois
traditionnel, en chinois simplifié ou en anglais, en assez grand pour la montrer à l'adversaire.

L'interface existe en français et en anglais (Réglages → Langue de l'app).

Aussi : wishlist avec prix d'alerte, liste d'échange et bilan d'un échange, coffrets scellés ou
ouverts avec leur contenu, ouverture de boosters, gains et pertes sur les cartes dont tu as noté
le prix payé, journal de tous les mouvements avec annulation, sauvegarde quotidienne.

## Comment ça marche

Un seul binaire Go, `collector`, sert l'application web et fait les relevés. Les données vivent
dans un fichier SQLite ; le stock ne change que par des lignes de journal, donc tout s'annule.

| Brique | Choix |
|---|---|
| Serveur | Go, SQLite (pilote pur Go, sans cgo) |
| Interface | React, TypeScript, Vite, TanStack Query ; embarquée dans le binaire |
| Déploiement | Docker Compose, Caddy pour le HTTPS local, minuteur systemd pour les relevés |

D'où viennent les données :

- **Catalogue** : [OpenRift](https://openrift.app) (cartes, impressions, produit Cardmarket de
  chacune), recoupé avec [RiftHunt](https://rifthunt.com). Deux sources en désaccord sur un produit :
  pas de rattachement automatique.
- **Prix** : les fichiers publics de Cardmarket (guide des prix et listes de produits). La cote est
  la « tendance des prix », le prix bas sert aux alertes. Chaque fichier publié est une lecture,
  gardée à son heure de publication.
- **Images** : téléchargées une fois, servies ensuite depuis la Raspberry.

L'application ne lit que ces fichiers et API publics, avec un trafic léger (deux passages par
jour). Elle n'envoie rien à Cardmarket et n'ouvre aucun port vers l'extérieur.

## Installation

Il faut Docker et Docker Compose, sur une Raspberry Pi ou n'importe quelle machine Linux.

```sh
git clone <ce dépôt> riftbound-collection
cd riftbound-collection/deploy

# Premier relevé : catalogue, prix, images (quelques minutes)
docker compose run --rm collector sync

# L'application, sur http://<machine>:4002
docker compose up -d --build app
```

Pour les relevés automatiques (10 h et 22 h), installer le minuteur fourni, après avoir adapté le
chemin dans `riftbound-sync.service` :

```sh
sudo cp riftbound-sync.service riftbound-sync.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now riftbound-sync.timer
```

Facultatif :

- **HTTPS local** (`docker compose up -d caddy`, avec `LAN_IP`, `LAN_NAME` et `LAN_HOST` dans `.env`) : nécessaire pour la
  caméra en direct, les notifications et la consultation hors ligne. Le certificat racine de Caddy
  s'installe une fois par appareil.
- **Alertes par courriel** : copier `.env.example` en `.env` et y mettre ses réglages SMTP.
- **Copie des sauvegardes** sur un second support : variable `BACKUP_MIRROR_DIR`.

### Commandes

```
collector serve                      l'application web et son API (ADDR, défaut :4002)
collector sync [--skip-images]       relevé complet : catalogue, prix, sauvegarde
collector backup                     sauvegarde seule
collector prices list|add|forget     lectures de prix gardées, ajout d'un fichier mis de côté
collector match list|set|ignore      produits Cardmarket restés sans carte
collector mail-test                  courriel d'essai
```

## Développement

```sh
go test ./...                        # serveur
cd web && npm install && npm test    # interface
npm run dev                          # avec, à côté : DATA_DIR=data ./collector serve
```

## Licence

[MIT](LICENSE).

## Mentions

Hextech Vault n'est ni approuvé ni sponsorisé par Riot Games. Riftbound, League of Legends et les
illustrations des cartes appartiennent à Riot Games. Les prix appartiennent à Cardmarket. Merci à
OpenRift et RiftHunt pour leurs données ouvertes.
