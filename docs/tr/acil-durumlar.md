# Acil durumlar

(English: [../emergencies.md](../emergencies.md))

Aşağıdan durumu bulun, adımları sırayla uygulayın. Dört durumda da **kullanıcılara
cihazlarını yeniden başlatmamalarını ve NetBird'ü kapatıp açmamalarını söyleyin.** Açık
bağlantılar bir süre çalışmaya devam eder; yeniden başlatılan cihaz sunucu dönene kadar
kimseye ulaşamaz.

| Ne görüyorsunuz? | Nereye bakmalı? |
| --- | --- |
| Panel ve konsol yanıt vermiyor | [Sunucu kaybedildi](#sunucu-kaybedildi) |
| Tarayıcıda ya da uyarıda "sertifika geçersiz" | [Sertifikanın süresi doldu](#sertifikanın-süresi-doldu) |
| Tek bir saha yok, diğerleri çalışıyor | [Bir saha çevrimdışı](#bir-saha-çevrimdışı) |
| Parolalar ya da anahtarlar kimsede yok | [Sorumlu kişi ayrıldı](#sorumlu-kişi-ayrıldı) |
| Cihaz, token ya da sunucu çalındı | [../security.md](../security.md) (İngilizce) |

## Sunucu kaybedildi

1. Sorun yalnızca programda mı? SSH ile bağlanıp bakın:
   ```
   systemctl status docker
   systemctl list-timers 'peergate-*'
   journalctl -u peergate-start -n 20
   peergate check host --dir /opt/peergate
   ```
   `peergate-start` her dakika yeniden dener. Diğer sunucunun etkin olduğunu söylüyorsa
   bu doğrudur: diğerini kullanın.
2. SSH yoksa sağlayıcının paneline bakın. Sunucu birkaç dakikada dönecekse beklemek hiçbir
   şey kaybettirmez.
3. Dönmüyorsa ve yedek sunucu varsa: [../deploy/failover.md](../deploy/failover.md). Önce
   eski sunucuyu kapatın. Özel yedek anahtarı gerekir. Cihazlar, DNS kaydı değiştikten
   sonra yaklaşık 10 dakika içinde geri gelir.
4. Yedek sunucu yoksa: [../deploy/backup.md](../deploy/backup.md), "Restoring a server".
   Yeni bir sunucu, en yeni yedek ve özel yedek anahtarı gerekir.

## Sertifikanın süresi doldu

Yenilenene kadar cihazlar sunucuyu kabul etmez; geçersiz sertifikalı bir sunucu yanıt
verdiği sürece diğeri de NetBird'ü başlatmaz.

1. Neyin yanlış olduğunu görün: `peergate check host --dir /opt/peergate`
2. Let's Encrypt kullanılıyorsa (varsayılan) Traefik 30 gün önceden yeniler; yani haftalardır
   başaramıyordur. Nedeni kayıtlarındadır:
   ```
   cd /opt/peergate && docker compose logs --tail 50 traefik
   ```
   Çoğunlukla Cloudflare token'ı silinmiş ya da süresi dolmuştur. Yenisini oluşturun
   ([../deploy/hardening.md](../deploy/hardening.md)), **iki** sunucuda da `.env` dosyasına
   yazın ve `docker compose up -d traefik` çalıştırın.
3. Kendi sertifikanızı kullanıyorsanız `certs/fullchain.pem` ve `certs/privkey.pem`
   dosyalarını değiştirin, sonra `docker compose restart traefik`.
4. 1. adımla yeniden denetleyin. Cihazlar kendiliğinden geri gelir.

## Bir saha çevrimdışı

1. Konsolda sahayı açın: ne zamandan beri ve hangi ağ geçidi?
2. Oradaki birine sorun: elektrik ve internet var mı? Neden çoğunlukla budur.
3. Ağ geçidinde, yerinde ya da başka bir yoldan:
   ```
   sh gateway-<saha>.sh status
   netbird status
   ```
4. "Management: Disconnected": ağ geçidi sunucuya ulaşamıyor. DNS'ini, saatini ve bir
   güvenlik duvarının dışarıya 443/tcp'yi engelleyip engellemediğini denetleyin.
5. Bağlı ama cihazlar yanıt vermiyorsa: ağ geçidi hâlâ eski adresiyle o LAN'da mı?
   `sh gateway-<saha>.sh install` ile onarın; istediğiniz zaman çalıştırabilirsiniz.
6. Makine bozulduysa: [../deploy/enroll.md](../deploy/enroll.md), "Replace a gateway".

## Sorumlu kişi ayrıldı

Bunun sorun olmaması için şunların her biri iki kişide bulunmalı: NetBird yönetici hesabı,
iki sunucuya SSH erişimi, sağlayıcı ve Cloudflare erişimi, özel yedek anahtarı.

1. **Konsol kullanıcısı** sunucuda değiştirilir: yeni kişi için
   `peergate user add <ad> operator`, ayrılan için `peergate user disable <ad>`.
2. **NetBird yöneticisi**: başka bir yönetici hesabı engeller, erişim token'larını ve
   cihazlarını siler.
3. **SSH**: kişinin anahtarını iki sunucuda da `authorized_keys` dosyasından silin. Hiç SSH
   erişimi kalmadıysa sağlayıcının kurtarma konsolunu kullanın.
4. **Özel yedek anahtarı kayıp**: `peergate backup keygen` ile yeni bir çift oluşturun, yeni
   açık anahtarı iki sunucuda `/etc/peergate/options` dosyasına yazın ve hemen yedek alın.
   Eski yedekleri artık kimse okuyamaz.
5. **Hiç NetBird yöneticisi kalmadı**: peergate bilerek bir arka kapı bırakmaz. Cihazlar ve
   sahalar çalışmaya devam eder. Sunucuda bir şey değiştirmeden önce destek alın ve önce
   yedekleyin: `systemctl start peergate-backup`.
6. Kişi dostça ayrılmadıysa: [../security.md](../security.md), "A token or a password of the
   console".
