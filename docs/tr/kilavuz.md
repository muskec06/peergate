# Boş sunucudan ulaşılan cihaza

(English: [../guide.md](../guide.md))

Bir sunucu, bir saha, bir kişi. Yaklaşık bir saat sürer; çoğu DNS ve hesapları beklemekle
geçer. Yedek sunucu sonradan eklenir: son bölüm.

## Gerekenler
| | |
| --- | --- |
| Sunucu | Debian ya da Ubuntu, 1 CPU, 2 GB RAM, 20 GB boş disk, genel IPv4 adresi, SSH ile root |
| Cloudflare'de bir alan adı | burada `netbird.example.com`; her yerde kendi adınızı yazın |
| Kendi bilgisayarınız | SSH'li Linux ya da macOS; ağ planı için ayrıca [OpenTofu](https://opentofu.org) 1.13.14 ya da yenisi (güvenlik düzeltmesi) |
| Sahada bir makine | systemd ya da OpenRC kullanan Linux, root, sahanın LAN'ında bir adres |
| `peergate` programı | sunucuda ve bilgisayarınızda, `/usr/local/bin` içinde |

`peergate version` ikisinde de çalışmalı. Size verilen arşivi açın. Arşiv yoksa `CGO_ENABLED=0 go build ./cmd/peergate`
ile derleyin; konsol için önce `web/` klasörünü derleyin.

## 1. Alan adı ve token
1. Cloudflare'de sunucunun adresiyle bir A kaydı `netbird` ekleyin: **DNS only** (gri bulut),
   TTL 1 dakika.
2. My Profile, API Tokens, Create Token, Custom: yalnızca bu alan için Zone / Zone / Read ve
   Zone / DNS / Edit. Sayfayı 2.3'e kadar açık tutun.

## 2. Sunucu
Sunucuda root olarak:

1. Docker'ı kurun: https://docs.docker.com/engine/install/. `docker compose version` 2 ya da
   üstünü göstermeli.
2. Kurulumu yazın:
   ```
   peergate init --role primary --domain netbird.example.com --acme-email siz@example.com --out /opt/peergate
   ```
   `/opt/peergate/.env` dosyasını sunucu dışında güvenli bir yere kopyalayın: onsuz
   veritabanı kullanılamaz.
3. Token'ı `/opt/peergate/.env` içinde `CF_DNS_API_TOKEN=` satırının sonuna yazın.
4. Sağlayıcının güvenlik duvarında 443/tcp'yi **yalnızca kendi adresinize** ve sunucunun
   kendisine açın; 6. adıma kadar buraya ulaşan herkes yönetici olabilir.
5. Denetleyin, sonra başlatın:
   ```
   peergate check host --dir /opt/peergate
   peergate start --dir /opt/peergate
   ```
   Başlatmadan önce hiç `fail` kalmamalı. Sertifika iki dakikayı bulabilir; o zamana kadar
   sonraki komut sertifikanın geçersiz olduğunu söyler.
6. İlk yöneticiyi oluşturun. Parolayı bir parola yöneticisinden alın:
   ```
   peergate setup --url https://netbird.example.com --email siz@example.com --name "Adınız"
   ```
7. Güvenlik duvarını herkese açın: 80/tcp, 443/tcp, 3478/udp. SSH yalnızca size.
8. `https://netbird.example.com` adresinde oturum açın. NetBird ilk girişte kendi cihaz ve
   kurallarını ekleyecek bir tanıtım önerir: "Skip to Dashboard" seçin.

## 3. Yedek
1. Sunucuda değil, kendi bilgisayarınızda:
   ```
   peergate backup keygen --out peergate-backup.key
   ```
   Dosyayı iki güvenli yerde saklayın. Gösterilen açık anahtarı (`age1...`) kopyalayın.
2. Sunucuda, açtığınız arşivin klasöründe, servisleri [../deploy/systemd.md](../deploy/systemd.md) sayfasındaki gibi kurun;
   açık anahtar `/etc/peergate/options` içine yazılır. Tek sunucuda `peergate-pull.timer`
   gerekmez.
3. Şimdi bir yedek alın ve bakın:
   ```
   systemctl start peergate-backup
   ls -l /var/backups/peergate
   ```
4. Yedeği bilgisayarınıza kopyalayıp çalıştığını kanıtlayın (orada Docker gerekir):
   ```
   peergate restore --file <yedek> --key peergate-backup.key --verify
   ```

## 4. Ağ planı
1. Bilgisayarınızda `examples/plan` klasörünü `my-plan` adıyla kopyalayın ve kendi git
   deponuz yapın. Sahanızı, LAN'ını ve rolleri yazın; dosyaları
   [../plan.md](../plan.md) açıklar.
2. Panelde Settings, Networks, "Network Range": `organization.yaml` içindeki aralığı yazın;
   ilk cihaz katılmadan önce. `peergate plan diff` ikisinin aynı olup olmadığını söyler.
3. Panelde: Users, kendi kullanıcınız, Access Tokens, Create Access Token, bir günlük. Hemen
   kopyalayın, yalnızca bir kez gösterilir. Sonra:
   ```
   export NB_MANAGEMENT_URL=https://netbird.example.com
   read -rs NB_PAT && export NB_PAT
   peergate plan check my-plan
   peergate plan apply --state my-plan-state my-plan
   ```
   Sonuncusu ne yapacağını ve bir kod gösterir. Komutu `--confirm <kod>` ile tekrarlayın.

## 5. Saha ve kişi
1. Sahanın ağ geçidi: [../deploy/enroll.md](../deploy/enroll.md), "A new site".
2. Dizüstü bilgisayarınız: aynı sayfa, "The device of a person".
3. Bilgisayardan sahadaki bir cihazı, örneğin web sayfasını, plandaki adresiyle açın.
   **Ulaşıldıysa ağ çalışıyor.**
4. Panelde Access Control, Policies: "Default" politikasını kapatın. Ulaşılması gerekenleri ve
   ulaşılmaması gerekenleri yeniden deneyin.

## 6. Konsol ve uyarılar
[../console.md](../console.md), sonra [../alerts.md](../alerts.md). Kendinize bir deneme
uyarısı gönderin.

## Sonra
- Yedek sunucu: [../deploy/install.md](../deploy/install.md), "With a standby". Kimse ağa
  bağımlı değilken bir kez geçişi deneyin: [../deploy/failover.md](../deploy/failover.md).
- Diğer sahalar ve kişiler, devir teslim ve takvim: [../deploy/rollout.md](../deploy/rollout.md).
- peergate ya da NetBird'ün yeni sürümü: [../deploy/upgrade.md](../deploy/upgrade.md).
- Bir şey çalınırsa: [../security.md](../security.md). Diğer aksaklıklar:
  [acil-durumlar.md](acil-durumlar.md).
