#pragma once
/*
 * Otomatik kapatma: APR maliyeti kazancı aşıyorsa APR'yi kapatır.
 * stdMs  : standart yolun kare süresi
 * aprMs  : APR yolunun toplam süresi (proxy + yeniden kullanım + ağır geçiş)
 * Canlı bir motorda stdMs yalnızca periyodik prob karelerinden gelebilir (yazılmadı).
 * Bu sürümde benchmark, ölçülmüş sürelerle sonradan simüle eder.
 */
class AprGovernor {
public:
    explicit AprGovernor(double margin = 0.97, int minSamples = 30,
                         int cooldownFrames = 120, double alpha = 0.1)
        : margin_(margin), minSamples_(minSamples), cooldown_(cooldownFrames), alpha_(alpha) {}

    bool enabled() const { return enabled_; }

    // Dönüş: bu karede APR açık muydu.
    bool Update(double stdMs, double aprMs) {
        const bool was = enabled_;
        if (enabled_) {
            if (n_ == 0) { emaStd_ = stdMs; emaApr_ = aprMs; }
            else {
                emaStd_ += alpha_ * (stdMs - emaStd_);
                emaApr_ += alpha_ * (aprMs - emaApr_);
            }
            ++n_;
            if (n_ >= minSamples_ && emaApr_ > emaStd_ * margin_) {
                enabled_ = false;
                coolLeft_ = cooldown_;
            }
        } else if (--coolLeft_ <= 0) {
            enabled_ = true;   // yeniden dene
            n_ = 0;
        }
        return was;
    }

private:
    double margin_;
    int minSamples_, cooldown_;
    double alpha_;
    bool enabled_ = true;
    int n_ = 0, coolLeft_ = 0;
    double emaStd_ = 0.0, emaApr_ = 0.0;
};
