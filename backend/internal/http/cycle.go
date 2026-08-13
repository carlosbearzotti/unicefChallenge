package http

import (
	"context"
	"log"
	"time"
)

// StartCycleLoop dispara o fechamento automático de ciclos (regra do Top 5).
// Se CYCLE_INTERVAL for 0, o cron fica desligado (fechamento manual via API).
func (s *Server) StartCycleLoop(ctx context.Context) {
	if s.cfg.CycleInterval <= 0 {
		log.Printf("cycle: cron desligado (CYCLE_INTERVAL=0); fechamento manual via POST /api/cycle/close")
		return
	}
	ticker := time.NewTicker(s.cfg.CycleInterval)
	defer ticker.Stop()
	log.Printf("cycle: cron ligado a cada %s (top %d, recompensa %s EDU, reset xp=%v)",
		s.cfg.CycleInterval, s.cfg.CycleTopN, s.cfg.CycleRewardPerWinner, s.cfg.CycleResetXP)
	for {
		select {
		case <-ctx.Done():
			log.Println("cycle: cron encerrado")
			return
		case <-ticker.C:
			res, err := s.store.CloseCycle(ctx, s.cfg.CycleTopN, s.cfg.CycleRewardPerWinner, s.cfg.CycleResetXP, "")
			if err != nil {
				log.Printf("cycle: fechamento falhou: %v", err)
				continue
			}
			log.Printf("cycle: ciclo %d fechado com %d premios (reset xp=%v)",
				res.Season, len(res.Awards), res.ResetXP)
		}
	}
}
